import { ChannelProvider, ChannelSendResult, ValidationResult, SMSMessage } from '../types';

export class MockSMSProvider implements ChannelProvider {
  readonly channel = 'sms';
  readonly name = 'mock-sms';
  
  private sentMessages: SMSMessage[] = [];

  async send(message: SMSMessage): Promise<ChannelSendResult> {
    console.log('[MockSMS] Sending SMS:', {
      to: message.to,
      body: message.body.substring(0, 50) + '...',
    });
    
    this.sentMessages.push(message);
    
    return {
      success: true,
      externalId: `mock_sms_${Date.now()}_${Math.random().toString(36).substring(7)}`,
      metadata: { provider: 'mock' },
    };
  }

  async sendBatch(messages: SMSMessage[]): Promise<ChannelSendResult[]> {
    return Promise.all(messages.map(m => this.send(m)));
  }

  async validate(message: SMSMessage): Promise<ValidationResult> {
    const errors: string[] = [];
    
    if (!message.to) errors.push('Missing recipient phone number');
    if (!message.body) errors.push('Missing message body');
    
    // Basic phone number validation (E.164 format)
    const phoneRegex = /^\+?[1-9]\d{1,14}$/;
    if (message.to && !phoneRegex.test(message.to.replace(/\s+/g, ''))) {
      errors.push('Invalid phone number format (use E.164 format)');
    }

    // SMS length check (160 chars for GSM-7, 70 for UCS-2)
    if (message.body && message.body.length > 1600) {
      errors.push('Message too long (max 1600 characters)');
    }

    return { valid: errors.length === 0, errors };
  }

  async healthCheck(): Promise<any> {
    return {
      healthy: true,
      latencyMs: 1,
      details: { 
        provider: 'mock',
        messagesSent: this.sentMessages.length,
      },
    };
  }

  getSentMessages(): SMSMessage[] {
    return this.sentMessages;
  }

  clear(): void {
    this.sentMessages = [];
  }
}

export class TwilioSMSProvider implements ChannelProvider {
  readonly channel = 'sms';
  readonly name = 'twilio';
  
  private accountSid: string;
  private authToken: string;
  private fromNumber: string;
  private messagingServiceSid?: string;

  constructor(config: any) {
    this.accountSid = config.accountSid;
    this.authToken = config.authToken;
    this.fromNumber = config.fromNumber;
    this.messagingServiceSid = config.messagingServiceSid;
    console.warn('TwilioSMSProvider is a placeholder - install twilio package for production use');
  }

  async send(message: SMSMessage): Promise<ChannelSendResult> {
    // In production:
    // const twilio = require('twilio')(this.accountSid, this.authToken);
    // const message = await twilio.messages.create({
    //   body: message.body,
    //   from: this.messagingServiceSid || this.fromNumber,
    //   to: message.to,
    //   mediaUrl: message.mediaUrls,
    // });
    
    return {
      success: true,
      externalId: `twilio_${Date.now()}`,
      metadata: { provider: 'twilio' },
    };
  }

  async sendBatch(messages: SMSMessage[]): Promise<ChannelSendResult[]> {
    return Promise.all(messages.map(m => this.send(m)));
  }

  async validate(message: SMSMessage): Promise<ValidationResult> {
    const errors: string[] = [];
    if (!message.to) errors.push('Missing recipient');
    if (!message.body) errors.push('Missing body');
    return { valid: errors.length === 0, errors };
  }

  async healthCheck(): Promise<any> {
    return { healthy: false, latencyMs: 0, details: { error: 'Not implemented' } };
  }
}