import { FastifyInstance, FastifyRequest, FastifyReply } from 'fastify';
import { NotificationService } from '../service/notification';
import { 
  SendNotificationRequest, 
  NotificationPreferences, 
  TemplateRenderRequest,
  BatchNotificationRequest,
  NotificationChannel,
  NotificationPriority,
} from '../types';
import { z } from 'zod';
import { generateId } from '../types';

// Validation schemas
const sendNotificationSchema = z.object({
  userId: z.string().uuid(),
  userType: z.enum(['customer', 'driver']),
  channel: z.enum(['email', 'sms', 'push', 'in_app']).optional(),
  templateId: z.string().min(1),
  subject: z.string().optional(),
  data: z.record(z.unknown()),
  priority: z.enum(['low', 'normal', 'high', 'urgent']).default('normal'),
  scheduledAt: z.string().datetime().optional(),
  idempotencyKey: z.string().optional(),
});

const batchNotificationSchema = z.object({
  notifications: z.array(z.object({
    userId: z.string().uuid(),
    userType: z.enum(['customer', 'driver']),
    channel: z.enum(['email', 'sms', 'push', 'in_app']).optional(),
    templateId: z.string().min(1),
    subject: z.string().optional(),
    data: z.record(z.unknown()),
    priority: z.enum(['low', 'normal', 'high', 'urgent']).default('normal'),
    scheduledAt: z.string().datetime().optional(),
    idempotencyKey: z.string().optional(),
  })).min(1).max(1000),
  batchId: z.string().uuid().optional(),
});

const preferencesSchema = z.object({
  email: z.boolean().optional(),
  sms: z.boolean().optional(),
  push: z.boolean().optional(),
  inApp: z.boolean().optional(),
  quietHoursStart: z.string().regex(/^([01]\d|2[0-3]):([0-5]\d)$/).optional(),
  quietHoursEnd: z.string().regex(/^([01]\d|2[0-3]):([0-5]\d)$/).optional(),
  timezone: z.string().optional(),
  categories: z.record(z.boolean()).optional(),
});

const templateRenderSchema = z.object({
  templateId: z.string().min(1),
  data: z.record(z.unknown()),
  locale: z.string().optional(),
});

const templateSchema = z.object({
  name: z.string().min(1),
  channel: z.enum(['email', 'sms', 'push', 'in_app']),
  subject: z.string().optional(),
  content: z.string().min(1),
  engine: z.enum(['handlebars', 'mjml']).default('handlebars'),
  variables: z.array(z.string()).default([]),
  locale: z.string().default('en'),
});

export async function registerNotificationRoutes(
  app: FastifyInstance,
  notificationService: NotificationService
) {
  // ============================================
  // Core Notification Endpoints
  // ============================================

  app.post<{ Body: SendNotificationRequest }>('/notifications', {
    schema: {
      body: sendNotificationSchema,
      response: {
        201: { $ref: 'Notification#' },
        400: { $ref: 'ErrorResponse#' },
        429: { $ref: 'ErrorResponse#' },
      },
    },
  }, async (request: FastifyRequest<{ Body: SendNotificationRequest }>, reply: FastifyReply) => {
    try {
      const notification = await notificationService.sendNotification(request.body);
      return reply.code(201).send(notification);
    } catch (error: any) {
      if (error.message.includes('Rate limit')) {
        return reply.code(429).send({ error: error.message });
      }
      return reply.code(400).send({ error: error.message });
    }
  });

  app.post<{ Body: BatchNotificationRequest }>('/notifications/batch', {
    schema: {
      body: batchNotificationSchema,
      response: {
        201: z.array(z.any()),
        400: { $ref: 'ErrorResponse#' },
      },
    },
  }, async (request: FastifyRequest<{ Body: BatchNotificationRequest }>, reply: FastifyReply) => {
    try {
      const notifications = await notificationService.sendBatchNotification(request.body);
      return reply.code(201).send(notifications);
    } catch (error: any) {
      return reply.code(400).send({ error: error.message });
    }
  });

  app.get<{ Params: { notificationId: string } }>('/notifications/:notificationId', {
    schema: {
      params: z.object({ notificationId: z.string().uuid() }),
      response: {
        200: { $ref: 'Notification#' },
        404: { $ref: 'ErrorResponse#' },
      },
    },
  }, async (request: FastifyRequest<{ Params: { notificationId: string } }>, reply: FastifyReply) => {
    const notification = await notificationService.getNotification(request.params.notificationId);
    if (!notification) {
      return reply.code(404).send({ error: 'Notification not found' });
    }
    return reply.send(notification);
  });

  app.get<{ Querystring: { userId: string; userType: string; limit?: number } }>('/notifications', {
    schema: {
      querystring: z.object({
        userId: z.string().uuid(),
        userType: z.enum(['customer', 'driver']),
        limit: z.number().int().positive().max(100).default(50),
      }),
      response: {
        200: z.array(z.any()),
      },
    },
  }, async (request: FastifyRequest<{ Querystring: { userId: string; userType: string; limit?: number } }>, reply: FastifyReply) => {
    const notifications = await notificationService.getNotificationsByUser(
      request.query.userId,
      request.query.userType,
      request.query.limit
    );
    return reply.send(notifications);
  });

  // ============================================
  // Preferences Endpoints
  // ============================================

  app.get<{ Params: { userId: string } }>('/users/:userId/preferences', {
    schema: {
      params: z.object({ userId: z.string().uuid() }),
      querystring: z.object({ userType: z.enum(['customer', 'driver']).default('customer') }),
      response: {
        200: { $ref: 'NotificationPreferences#' },
        404: { $ref: 'ErrorResponse#' },
      },
    },
  }, async (request: FastifyRequest<{ Params: { userId: string }; Querystring: { userType?: string } }>, reply: FastifyReply) => {
    const userType = request.query.userType || 'customer';
    const prefs = await notificationService.getPreferences(request.params.userId, userType);
    return reply.send(prefs);
  });

  app.put<{ Params: { userId: string }; Body: Partial<NotificationPreferences> }>('/users/:userId/preferences', {
    schema: {
      params: z.object({ userId: z.string().uuid() }),
      querystring: z.object({ userType: z.enum(['customer', 'driver']).default('customer') }),
      body: preferencesSchema,
      response: {
        200: { $ref: 'NotificationPreferences#' },
        400: { $ref: 'ErrorResponse#' },
      },
    },
  }, async (request: FastifyRequest<{ Params: { userId: string }; Querystring: { userType?: string }; Body: Partial<NotificationPreferences> }>, reply: FastifyReply) => {
    const userType = request.query.userType || 'customer';
    const prefs = await notificationService.updatePreferences(request.params.userId, userType, request.body);
    return reply.send(prefs);
  });

  // ============================================
  // Template Endpoints
  // ============================================

  app.post('/templates', {
    schema: {
      body: templateSchema,
      response: {
        201: { $ref: 'NotificationTemplate#' },
        400: { $ref: 'ErrorResponse#' },
      },
    },
  }, async (request: FastifyRequest<{ Body: any }>, reply: FastifyReply) => {
    try {
      const template = await notificationService.createTemplate(request.body);
      return reply.code(201).send(template);
    } catch (error: any) {
      return reply.code(400).send({ error: error.message });
    }
  });

  app.get('/templates', {
    schema: {
      response: {
        200: z.array(z.any()),
      },
    },
  }, async (_request: FastifyRequest, reply: FastifyReply) => {
    const templates = await notificationService.listTemplates();
    return reply.send(templates);
  });

  app.get<{ Params: { templateId: string } }>('/templates/:templateId', {
    schema: {
      params: z.object({ templateId: z.string() }),
      response: {
        200: { $ref: 'NotificationTemplate#' },
        404: { $ref: 'ErrorResponse#' },
      },
    },
  }, async (request: FastifyRequest<{ Params: { templateId: string } }>, reply: FastifyReply) => {
    const template = await notificationService.getTemplate(request.params.templateId);
    if (!template) {
      return reply.code(404).send({ error: 'Template not found' });
    }
    return reply.send(template);
  });

  app.put<{ Params: { templateId: string }; Body: Partial<any> }>('/templates/:templateId', {
    schema: {
      params: z.object({ templateId: z.string() }),
      body: templateSchema.partial(),
      response: {
        200: { $ref: 'NotificationTemplate#' },
        404: { $ref: 'ErrorResponse#' },
      },
    },
  }, async (request: FastifyRequest<{ Params: { templateId: string }; Body: Partial<any> }>, reply: FastifyReply) => {
    try {
      const template = await notificationService.updateTemplate(request.params.templateId, request.body);
      return reply.send(template);
    } catch (error: any) {
      return reply.code(404).send({ error: error.message });
    }
  });

  app.post<{ Body: TemplateRenderRequest }>('/templates/render', {
    schema: {
      body: templateRenderSchema,
      response: {
        200: { $ref: 'TemplateRenderResult#' },
        400: { $ref: 'ErrorResponse#' },
        404: { $ref: 'ErrorResponse#' },
      },
    },
  }, async (request: FastifyRequest<{ Body: TemplateRenderRequest }>, reply: FastifyReply) => {
    try {
      const result = await notificationService.renderTemplate(request.body);
      return reply.send(result);
    } catch (error: any) {
      if (error.message.includes('not found')) {
        return reply.code(404).send({ error: error.message });
      }
      return reply.code(400).send({ error: error.message });
    }
  });

  // ============================================
  // Delivery Receipt (Webhook)
  // ============================================

  app.post('/webhooks/delivery', {
    schema: {
      body: z.object({
        notificationId: z.string().uuid(),
        channel: z.enum(['email', 'sms', 'push', 'in_app']),
        status: z.enum(['sent', 'delivered', 'failed', 'bounced', 'opened', 'clicked']),
        externalId: z.string().optional(),
        deliveredAt: z.string().datetime().optional(),
        error: z.string().optional(),
      }),
      response: {
        200: z.object({ received: z.boolean() }),
      },
    },
  }, async (request: FastifyRequest<{ Body: any }>, reply: FastifyReply) => {
    await notificationService.handleDeliveryReceipt(request.body);
    return reply.send({ received: true });
  });

  // ============================================
  // Admin / Monitoring Endpoints
  // ============================================

  app.get('/admin/health/channels', async (_request: FastifyRequest, reply: FastifyReply) => {
    const health = await notificationService.getChannelHealth();
    return reply.send(health);
  });

  app.get('/admin/stats/queue', async (_request: FastifyRequest, reply: FastifyReply) => {
    const stats = await notificationService.getQueueStats();
    return reply.send(stats);
  });

  app.post('/admin/retry', async (_request: FastifyRequest, reply: FastifyReply) => {
    const retried = await notificationService.retryFailedNotifications();
    return reply.send({ retried, message: `Retried ${retried} failed notifications` });
  });

  app.get<{ Params: { userId: string } }>('/admin/ratelimit/:userId', {
    schema: {
      params: z.object({ userId: z.string().uuid() }),
      querystring: z.object({ channel: z.enum(['email', 'sms', 'push', 'in_app']) }),
      response: {
        200: { $ref: 'RateLimitStatus#' },
      },
    },
  }, async (request: FastifyRequest<{ Params: { userId: string }; Querystring: { channel: string } }>, reply: FastifyReply) => {
    const status = await notificationService.checkRateLimit(request.params.userId, request.query.channel);
    return reply.send(status);
  });

  // ============================================
  // Webhook for NATS Events (Internal)
  // ============================================

  app.post('/internal/events/ride', {
    schema: {
      body: z.object({
        eventId: z.string().uuid(),
        eventType: z.string(),
        timestamp: z.string().datetime(),
        payload: z.object({
          rideId: z.string().uuid(),
          customerId: z.string().uuid().optional(),
          driverId: z.string().uuid().optional(),
          status: z.string(),
          pickupLocation: z.object({ lat: z.number(), lng: z.number(), address: z.string() }).optional(),
          dropoffLocation: z.object({ lat: z.number(), lng: z.number(), address: z.string() }).optional(),
          fareAmount: z.number().optional(),
          currency: z.string().optional(),
        }),
      }),
    },
  }, async (request: FastifyRequest<{ Body: any }>, reply: FastifyReply) => {
    // Handle ride events and send notifications
    const { eventType, payload } = request.body;
    
    const eventHandlers: Record<string, () => Promise<void>> = {
      'ride.requested': async () => {
        if (payload.customerId) {
          await notificationService.sendNotification({
            userId: payload.customerId,
            userType: 'customer',
            templateId: 'ride_requested_email',
            data: {
              customer_name: payload.customer_name || 'Customer',
              pickup_address: payload.pickupLocation?.address || 'Unknown',
              dropoff_address: payload.dropoffLocation?.address || 'Unknown',
              estimated_fare: payload.fareAmount || 0,
              app_url: 'https://app.rideshare.com',
            },
            priority: 'high',
          });
        }
      },
      'ride.driver_assigned': async () => {
        if (payload.customerId) {
          await notificationService.sendNotification({
            userId: payload.customerId,
            userType: 'customer',
            templateId: 'driver_assigned_sms',
            channel: 'sms',
            data: {
              driver_name: payload.driver_name || 'Your driver',
              vehicle_type: payload.vehicle_type || 'car',
              vehicle_plate: payload.vehicle_plate || 'Unknown',
              eta_minutes: payload.eta_minutes || 5,
              tracking_url: `https://app.rideshare.com/track/${payload.rideId}`,
            },
            priority: 'high',
          });
        }
      },
      'ride.completed': async () => {
        if (payload.customerId) {
          await notificationService.sendNotification({
            userId: payload.customerId,
            userType: 'customer',
            templateId: 'ride_completed_email',
            data: {
              customer_name: payload.customer_name || 'Customer',
              distance_km: (payload.fareAmount ? (payload.fareAmount / 100) / 2 : 0).toFixed(1),
              duration_minutes: payload.duration_minutes || 15,
              total_fare: payload.fareAmount || 0,
              payment_method: 'Card ending in 4242',
              rate_url: `https://app.rideshare.com/rate/${payload.rideId}`,
            },
            priority: 'normal',
          });
        }
      },
      'ride.cancelled': async () => {
        if (payload.customerId) {
          await notificationService.sendNotification({
            userId: payload.customerId,
            userType: 'customer',
            templateId: 'ride_cancelled_email',
            data: {
              customer_name: payload.customer_name || 'Customer',
              cancellation_reason: payload.cancellation_reason || 'Driver unavailable',
              app_url: 'https://app.rideshare.com',
            },
            priority: 'high',
          });
        }
      },
    };

    if (eventHandlers[eventType]) {
      await eventHandlers[eventType]();
    }

    return reply.send({ received: true, eventType });
  });

  app.post('/internal/events/payment', {
    schema: {
      body: z.object({
        eventId: z.string().uuid(),
        eventType: z.string(),
        timestamp: z.string().datetime(),
        payload: z.object({
          paymentId: z.string().uuid(),
          rideId: z.string().uuid(),
          customerId: z.string().uuid(),
          amount: z.number(),
          currency: z.string(),
          status: z.string(),
        }),
      }),
    },
  }, async (request: FastifyRequest<{ Body: any }>, reply: FastifyReply) => {
    // Handle payment events
    return reply.send({ received: true });
  });

  app.post('/internal/events/driver', {
    schema: {
      body: z.object({
        eventId: z.string().uuid(),
        eventType: z.string(),
        timestamp: z.string().datetime(),
        payload: z.object({
          driverId: z.string().uuid(),
          eventType: z.enum(['online', 'offline', 'ride_assigned', 'ride_started', 'ride_completed']),
          rideId: z.string().uuid().optional(),
          location: z.object({ lat: z.number(), lng: z.number() }).optional(),
        }),
      }),
    },
  }, async (request: FastifyRequest<{ Body: any }>, reply: FastifyReply) => {
    // Handle driver events
    return reply.send({ received: true });
  });

  // Health check
  app.get('/health', async () => ({ status: 'healthy', service: 'notification-service' }));
  app.get('/ready', async () => ({ status: 'ready', service: 'notification-service' }));
}