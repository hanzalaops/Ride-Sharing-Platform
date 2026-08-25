import { 
  NotificationService as NotificationServiceInterface,
  Notification, 
  SendNotificationRequest, 
  NotificationPreferences,
  NotificationTemplate,
  NotificationChannel,
  NotificationStatus,
  NotificationPriority,
  TemplateRenderRequest,
  TemplateRenderResult,
  BatchNotificationRequest,
  DeliveryReceipt,
  NotificationEvent,
  RateLimitConfig,
  RateLimitStatus,
  RetryPolicy,
  RetryContext,
} from '../types';
import { TemplateService } from '../template/engine';
import { ChannelFactory } from '../channel/factory';
import { generateId } from '../types';
import { Redis } from 'ioredis';
import { EventEmitter } from 'events';

export interface NotificationService extends NotificationServiceInterface {
  // Core
  sendNotification(request: SendNotificationRequest): Promise<Notification>;
  sendBatchNotification(request: any): Promise<Notification[]>;
  getNotification(notificationId: string): Promise<Notification | null>;
  getNotificationsByUser(userId: string, userType: string, limit?: number): Promise<Notification[]>;
  
  // Preferences
  getPreferences(userId: string, userType: string): Promise<NotificationPreferences>;
  updatePreferences(userId: string, userType: string, prefs: Partial<NotificationPreferences>): Promise<NotificationPreferences>;
  
  // Templates
  getTemplate(templateId: string): Promise<NotificationTemplate | null>;
  renderTemplate(request: TemplateRenderRequest): Promise<TemplateRenderResult>;
  createTemplate(template: Partial<NotificationTemplate>): Promise<NotificationTemplate>;
  updateTemplate(templateId: string, updates: Partial<NotificationTemplate>): Promise<NotificationTemplate>;
  listTemplates(): Promise<NotificationTemplate[]>;
  
  // Delivery
  handleDeliveryReceipt(receipt: DeliveryReceipt): Promise<void>;
  retryFailedNotifications(): Promise<number>;
  
  // Rate limiting
  checkRateLimit(userId: string, channel: string): Promise<RateLimitStatus>;
  
  // Admin
  getChannelHealth(): Promise<Record<string, any>>;
  getQueueStats(): Promise<any>;
}

export class NotificationServiceImpl extends EventEmitter implements NotificationService {
  private templateService: TemplateService;
  private channelFactory: ChannelFactory;
  private redis: Redis;
  private config: any;
  
  // In-memory stores (replace with database in production)
  private notifications: Map<string, Notification> = new Map();
  private preferences: Map<string, NotificationPreferences> = new Map();
  private templates: Map<string, any> = new Map();
  
  // Rate limiting
  private rateLimitConfig: RateLimitConfig = {
    perUserPerHour: 100,
    perUserPerDay: 500,
  };
  
  // Retry policy
  private retryPolicy: RetryPolicy = {
    maxAttempts: 5,
    baseDelayMs: 1000,
    maxDelayMs: 300000,
    exponentialBase: 2,
    retryableErrors: ['network_error', 'timeout', 'rate_limited', 'temporary_failure'],
  };
  
  // Retry queue
  private retryQueue: Map<string, RetryContext> = new Map();

  constructor(config: any, redis: Redis) {
    super();
    this.config = config;
    this.redis = redis;
    
    // Initialize services
    this.templateService = new TemplateService(
      config.notification.templates.directory,
      config.notification.templates.auto_reload
    );
    this.channelFactory = new ChannelFactory(config);
    
    // Start background workers
    this.startRetryWorker();
    this.startBatchWorker();
    
    console.log('Notification service initialized');
  }

  // ============================================
  // Core Notification Operations
  // ============================================

  async sendNotification(request: SendNotificationRequest): Promise<Notification> {
    const idempotencyKey = request.idempotencyKey || `notif_${Date.now()}_${Math.random().toString(36).substring(7)}`;
    
    // Check idempotency
    const existing = this.notifications.get(idempotencyKey);
    if (existing) {
      return existing;
    }

    // Check user preferences
    const prefs = await this.getPreferences(request.userId, request.userType);
    const channel = request.channel || prefs.defaultChannel || 'email';
    
    if (!this.isChannelEnabled(prefs, channel)) {
      throw new Error(`Channel ${channel} is disabled for this user`);
    }

    // Check rate limits
    const rateLimit = await this.checkRateLimit(request.userId, channel);
    if (!rateLimit.allowed) {
      throw new Error(`Rate limit exceeded for ${channel}`);
    }

    // Check quiet hours
    if (this.isQuietHours(prefs)) {
      // Schedule for after quiet hours
      request.scheduledAt = this.getNextAvailableTime(prefs);
    }

    // Render template
    const rendered = await this.templateService.render({
      templateId: request.templateId,
      data: request.data,
      locale: request.locale,
    });

    // Create notification
    const notification: Notification = {
      id: generateId(),
      userId: request.userId,
      userType: request.userType,
      channel,
      templateId: request.templateId,
      subject: rendered.subject,
      content: rendered.html,
      data: request.data,
      status: request.scheduledAt ? NotificationStatus.PENDING : NotificationStatus.QUEUED,
      priority: request.priority || NotificationPriority.NORMAL,
      scheduledAt: request.scheduledAt,
      metadata: { idempotencyKey, ...request.metadata },
      createdAt: new Date(),
      updatedAt: new Date(),
    };

    this.notifications.set(notification.id, notification);
    this.notifications.set(idempotencyKey, notification);

    // Send immediately if not scheduled
    if (!request.scheduledAt) {
      this.sendNotification(notification);
    } else {
      // Schedule for later
      this.scheduleNotification(notification);
    }

    return notification;
  }

  async sendBatchNotification(request: BatchNotificationRequest): Promise<Notification[]> {
    const results: Notification[] = [];
    
    for (const notifRequest of request.notifications) {
      try {
        const notification = await this.sendNotification(notifRequest);
        results.push(notification);
      } catch (error: any) {
        console.error('Batch notification failed:', error);
        // Continue with other notifications
      }
    }
    
    return results;
  }

  async getNotification(notificationId: string): Promise<any | null> {
    return this.notifications.get(notificationId) || null;
  }

  async getNotificationsByUser(userId: string, userType: string, limit = 50): Promise<any[]> {
    return Array.from(this.notifications.values())
      .filter(n => n.userId === userId && n.userType === userType)
      .sort((a, b) => b.createdAt.getTime() - a.createdAt.getTime())
      .slice(0, limit);
  }

  // ============================================
  // Preferences
  // ============================================

  async getPreferences(userId: string, userType: string): Promise<any> {
    const key = `${userType}:${userId}`;
    let prefs = this.preferences.get(key);
    
    if (!prefs) {
      // Create default preferences
      prefs = {
        userId,
        userType: userType as 'customer' | 'driver',
        email: true,
        sms: true,
        push: true,
        inApp: true,
        timezone: 'UTC',
        categories: {},
        createdAt: new Date(),
        updatedAt: new Date(),
      };
      this.preferences.set(key, prefs);
    }
    
    return prefs;
  }

  async updatePreferences(userId: string, userType: string, prefs: Partial<any>): Promise<any> {
    const key = `${userType}:${userId}`;
    const existing = await this.getPreferences(userId, userType);
    const updated = { ...existing, ...prefs, updatedAt: new Date() };
    this.preferences.set(key, updated);
    return updated;
  }

  // ============================================
  // Templates
  // ============================================

  async getTemplate(templateId: string): Promise<any | null> {
    return this.templateService.getTemplate(templateId) || null;
  }

  async renderTemplate(request: any): Promise<any> {
    return this.templateService.render(request);
  }

  async createTemplate(template: Partial<any>): Promise<any> {
    // In production, save to database
    return { ...template, id: `template_${Date.now()}`, createdAt: new Date(), updatedAt: new Date() };
  }

  async updateTemplate(templateId: string, updates: Partial<any>): Promise<any> {
    // In production, update in database
    return { id: templateId, ...updates, updatedAt: new Date() };
  }

  async listTemplates(): Promise<any[]> {
    return this.templateService.listTemplates();
  }

  async renderTemplateDirect(request: TemplateRenderRequest): Promise<any> {
    return this.templateService.render(request);
  }

  // ============================================
  // Delivery Handling
  // ============================================

  async handleDeliveryReceipt(receipt: any): Promise<void> {
    const notification = this.notifications.get(receipt.notificationId);
    if (!notification) return;

    notification.status = receipt.status;
    notification.externalId = receipt.externalId;
    
    if (receipt.status === 'delivered') {
      notification.deliveredAt = new Date();
    } else if (receipt.status === 'failed') {
      notification.failedAt = new Date();
      notification.failureReason = receipt.error;
      
      // Schedule retry if applicable
      await this.scheduleRetry(notification);
    }
    
    notification.updatedAt = new Date();
    
    // Emit event for tracking
    this.emit('delivery:receipt', receipt);
  }

  async retryFailedNotifications(): Promise<number> {
    let retried = 0;
    
    for (const notification of this.notifications.values()) {
      if (notification.status === NotificationStatus.FAILED && this.shouldRetry(notification)) {
        await this.sendNotificationInternal(notification);
        retried++;
      }
    }
    
    return retried;
  }

  // ============================================
  // Rate Limiting
  // ============================================

  async checkRateLimit(userId: string, channel: string): Promise<any> {
    const key = `ratelimit:${userId}:${channel}:${Math.floor(Date.now() / 3600000)}`;
    
    const current = await this.redis.incr(key);
    if (current === 1) {
      await this.redis.expire(key, 3600); // 1 hour
    }
    
    const limit = this.rateLimitConfig.perUserPerHour;
    const allowed = current <= limit;
    
    return {
      allowed,
      remaining: Math.max(0, limit - current),
      resetAt: new Date((Math.floor(Date.now() / 3600000) + 1) * 3600000),
      limit,
    };
  }

  // ============================================
  // Admin / Monitoring
  // ============================================

  async getChannelHealth(): Promise<Record<string, any>> {
    return this.channelFactory.healthCheckAll();
  }

  async getQueueStats(): Promise<any> {
    const pending = Array.from(this.notifications.values()).filter(n => n.status === 'queued').length;
    const pendingScheduled = Array.from(this.notifications.values()).filter(n => n.status === 'pending').length;
    const failed = Array.from(this.notifications.values()).filter(n => n.status === 'failed').length;
    const sent = Array.from(this.notifications.values()).filter(n => n.status === 'sent' || n.status === 'delivered').length;
    
    return {
      total: this.notifications.size,
      queued: this.notifications.size,
      pending: pendingScheduled,
      failed,
      sent,
      retryQueue: this.retryQueue.size,
    };
  }

  // ============================================
  // Private Methods
  // ============================================

  private async sendNotificationInternal(notification: any): Promise<void> {
    try {
      const provider = this.channelFactory.getProvider(notification.channel);
      
      // Update status
      notification.status = NotificationStatus.QUEUED;
      notification.updatedAt = new Date();
      
      // Build message based on channel
      const message = this.buildMessage(notification);
      
      // Send
      const result = await provider.send(message);
      
      if (result.success) {
        notification.status = NotificationStatus.SENT;
        notification.sentAt = new Date();
        notification.externalId = result.externalId;
      } else {
        notification.status = NotificationStatus.FAILED;
        notification.failedAt = new Date();
        notification.failureReason = result.error;
        await this.scheduleRetry(notification);
      }
      
      notification.updatedAt = new Date();
      this.emit('notification:sent', notification);
      
    } catch (error: any) {
      notification.status = NotificationStatus.FAILED;
      notification.failedAt = new Date();
      notification.failureReason = error.message;
      notification.updatedAt = new Date();
      
      await this.scheduleRetry(notification);
      this.emit('notification:error', { notification, error });
    }
  }

  private buildMessage(notification: any): any {
    const data = notification.data;
    
    switch (notification.channel) {
      case 'email':
        return {
          to: data.email || `${data.userId}@example.com`, // In production, fetch from user service
          from: 'noreply@rideshare.com',
          fromName: 'RideShare',
          subject: notification.subject || 'Notification from RideShare',
          html: notification.content,
          text: notification.content.replace(/<[^>]*>/g, '').substring(0, 200),
        };
      case 'sms':
        return {
          to: data.phone || '+15551234567', // In production, fetch from user service
          from: '+15550000000',
          body: notification.content.replace(/<[^>]*>/g, '').substring(0, 1600),
        };
      case 'push':
        return {
          token: data.pushToken || 'mock_token',
          title: notification.subject || 'Notification',
          body: notification.content.replace(/<[^>]*>/g, '').substring(0, 200),
          data: { notificationId: notification.id, ...data },
        };
      case 'in_app':
        return {
          userId: notification.userId,
          title: notification.subject || 'Notification',
          body: notification.content.replace(/<[^>]*>/g, '').substring(0, 500),
          data: { notificationId: notification.id, ...data },
        };
      default:
        throw new Error(`Unknown channel: ${notification.channel}`);
    }
  }

  private isChannelEnabled(prefs: any, channel: string): boolean {
    switch (channel) {
      case 'email': return prefs.email;
      case 'sms': return prefs.sms;
      case 'push': return prefs.push;
      case 'in_app': return prefs.inApp;
      default: return true;
    }
  }

  private isQuietHours(prefs: any): boolean {
    if (!prefs.quietHoursStart || !prefs.quietHoursEnd) return false;
    
    const now = new Date();
    const userTime = new Date(now.toLocaleString('en-US', { timeZone: prefs.timezone }));
    const currentMinutes = userTime.getHours() * 60 + userTime.getMinutes();
    
    const [startH, startM] = prefs.quietHoursStart.split(':').map(Number);
    const [endH, endM] = prefs.quietHoursEnd.split(':').map(Number);
    
    const startMinutes = startH * 60 + startM;
    const endMinutes = endH * 60 + endM;
    
    if (startMinutes <= endMinutes) {
      return currentMinutes >= startMinutes && currentMinutes <= endMinutes;
    } else {
      // Overnight quiet hours
      return currentMinutes >= startMinutes || currentMinutes <= endMinutes;
    }
  }

  private getNextAvailableTime(prefs: any): Date {
    const now = new Date();
    const userTime = new Date(now.toLocaleString('en-US', { timeZone: prefs.timezone }));
    const [endH, endM] = prefs.quietHoursEnd?.split(':').map(Number) || [8, 0];
    
    userTime.setHours(endH, endM, 0, 0);
    if (userTime <= now) {
      userTime.setDate(userTime.getDate() + 1);
    }
    
    return new Date(userTime.toLocaleString('en-US', { timeZone: 'UTC' }));
  }

  private async sendNotification(notification: any): Promise<void> {
    notification.status = 'queued';
    this.emit('notification:queued', notification);
    
    // For high priority, send immediately
    if (notification.priority === 'urgent' || notification.priority === 'high') {
      await this.sendNotificationInternal(notification);
    } else {
      // Add to batch queue
      await this.addToBatchQueue(notification);
    }
  }

  private batchQueue: any[] = [];
  private batchFlushInterval: any;

  private startBatchWorker(): void {
    const flushInterval = this.config.notification.batch.flush_interval_ms || 5000;
    const maxBatchSize = this.config.notification.batch.max_batch_size || 100;
    
    this.batchFlushInterval = setInterval(async () => {
      if (this.batchQueue.length === 0) return;
      
      const batch = this.batchQueue.splice(0, maxBatchSize);
      
      // Group by channel for batch sending
      const byChannel = new Map<string, any[]>();
      for (const notif of batch) {
        const channelNotifs = byChannel.get(notif.channel) || [];
        channelNotifs.push(notif);
        byChannel.set(notif.channel, channelNotifs);
      }
      
      // Send batches per channel
      for (const [channel, notifications] of byChannel) {
        const provider = this.channelFactory.getProvider(channel as any);
        const messages = notifications.map(n => this.buildMessage(n));
        
        try {
          await provider.sendBatch(messages);
          for (const n of notifications) {
            n.status = 'sent';
            n.sentAt = new Date();
            n.updatedAt = new Date();
          }
        } catch (error) {
          for (const n of notifications) {
            n.status = 'failed';
            n.failedAt = new Date();
            n.failureReason = error.message;
            await this.scheduleRetry(n);
          }
        }
      }
    }, flushInterval);
  }

  private async addToBatchQueue(notification: any): Promise<void> {
    this.batchQueue.push(notification);
  }

  private async scheduleNotification(notification: any): Promise<void> {
    if (!notification.scheduledAt) return;
    
    const delay = notification.scheduledAt.getTime() - Date.now();
    if (delay <= 0) {
      await this.sendNotification(notification);
      return;
    }
    
    setTimeout(() => this.sendNotification(notification), delay);
  }

  private shouldRetry(notification: any): boolean {
    // Check retry count from metadata
    const retryCount = notification.metadata?.retryCount || 0;
    return retryCount < 3; // Max 3 retries
  }

  private async scheduleRetry(notification: any): Promise<void> {
    const retryCount = (notification.metadata?.retryCount || 0) + 1;
    notification.metadata = { ...notification.metadata, retryCount };
    
    const delay = Math.min(
      1000 * Math.pow(2, retryCount - 1), // Exponential backoff
      300000 // Max 5 minutes
    );
    
    setTimeout(() => this.sendNotificationInternal(notification), delay);
  }
}