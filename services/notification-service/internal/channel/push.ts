import { ChannelProvider, ChannelSendResult, ValidationResult, PushMessage } from '../types';

export class MockPushProvider implements ChannelProvider {
  readonly channel = 'push';
  readonly name = 'mock-push';
  
  private sentMessages: PushMessage[] = [];

  async send(message: PushMessage): Promise<ChannelSendResult> {
    console.log('[MockPush] Sending push notification:', {
      token: message.token.substring(0, 20) + '...',
      title: message.title,
      body: message.body,
    });
    
    this.sentMessages.push(message);
    
    return {
      success: true,
      externalId: `mock_push_${Date.now()}_${Math.random().toString(36).substring(7)}`,
      metadata: { provider: 'mock' },
    };
  }

  async sendBatch(messages: PushMessage[]): Promise<ChannelSendResult[]> {
    return Promise.all(messages.map(m => this.send(m)));
  }

  async validate(message: PushMessage): Promise<ValidationResult> {
    const errors: string[] = [];
    
    if (!message.token) errors.push('Missing device token');
    if (!message.title && !message.body) errors.push('Missing title and body');
    
    return { valid: errors.length === 0, errors };
  }

  async healthCheck(): Promise<any> {
    return {
      healthy: true,
      latencyMs: 1,
      details: { 
        provider: 'mock',
        notificationsSent: this.sentMessages.length,
      },
    };
  }

  getSentMessages(): PushMessage[] {
    return this.sentMessages;
  }

  clear(): void {
    this.sentMessages = [];
  }
}

export class FirebasePushProvider implements ChannelProvider {
  readonly channel = 'push';
  readonly name = 'firebase';
  
  private projectId: string;
  private privateKey: string;
  private clientEmail: string;

  constructor(config: any) {
    this.projectId = config.projectId;
    this.privateKey = config.privateKey;
    this.clientEmail = config.clientEmail;
    console.warn('FirebasePushProvider is a placeholder - install firebase-admin for production use');
  }

  async send(message: PushMessage): Promise<any> {
    // In production:
    // const admin = require('firebase-admin');
    // if (!admin.apps.length) {
    //   admin.initializeApp({
    //     credential: admin.credential.cert({
    //       projectId: this.projectId,
    //       clientEmail: this.clientEmail,
    //       privateKey: this.privateKey.replace(/\\n/g, '\n'),
    //     }),
    //   });
    // }
    // await admin.messaging().send({
    //   token: message.token,
    //   notification: { title: message.title, body: message.body },
    //   data: message.data,
    //   android: { notification: { clickAction: message.clickAction } },
    //   apns: { payload: { aps: { badge: message.badge, sound: message.sound } } },
    // });
    
    return {
      success: true,
      externalId: `firebase_${Date.now()}`,
      metadata: { provider: 'firebase' },
    };
  }

  async sendBatch(messages: PushMessage[]): Promise<any[]> {
    return Promise.all(messages.map(m => this.send(m)));
  }

  async validate(message: PushMessage): Promise<ValidationResult> {
    const errors: string[] = [];
    if (!message.token) errors.push('Missing device token');
    return { valid: errors.length === 0, errors };
  }

  async healthCheck(): Promise<any> {
    return { healthy: false, latencyMs: 0, details: { error: 'Not implemented' } };
  }
}

export class APNSPushProvider implements ChannelProvider {
  readonly channel = 'push';
  readonly name = 'apns';
  
  private config: any;

  constructor(config: any) {
    this.config = config;
    console.warn('APNSPushProvider is a placeholder - install apn for production use');
  }

  async send(message: any): Promise<any> {
    // In production with apn:
    // const apn = require('apn');
    // const provider = new apn.Provider({
    //   token: { key: this.config.privateKey, keyId: this.config.keyId, teamId: this.config.teamId },
    //   production: this.config.production,
    // });
    // const notification = new apn.Notification({
    //   topic: this.config.bundleId,
    //   alert: { title: message.title, body: message.body },
    //   payload: message.data,
    //   badge: message.badge,
    //   sound: message.sound,
    // });
    // await provider.send(notification, message.token);
    
    return {
      success: true,
      externalId: `apns_${Date.now()}`,
      metadata: { provider: 'apns' },
    };
  }

  async sendBatch(messages: any[]): Promise<any[]> {
    return Promise.all(messages.map(m => this.send(m)));
  }

  async validate(message: any): Promise<any> {
    const errors: string[] = [];
    if (!message.token) errors.push('Missing device token');
    return { valid: errors.length === 0, errors };
  }

  async healthCheck(): Promise<any> {
    return { healthy: false, latencyMs: 0, details: { error: 'Not implemented' } };
  }
}