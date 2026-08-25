import { ChannelProvider, ChannelSendResult, ValidationResult, ProviderHealth, EmailMessage } from '../types';

export class MockEmailProvider implements ChannelProvider {
  readonly channel = 'email';
  readonly name = 'mock-email';
  
  private sentEmails: EmailMessage[] = [];

  async send(message: EmailMessage): Promise<ChannelSendResult> {
    console.log('[MockEmail] Sending email:', {
      to: message.to,
      subject: message.subject,
    });
    
    this.sentEmails.push(message);
    
    return {
      success: true,
      externalId: `mock_email_${Date.now()}_${Math.random().toString(36).substring(7)}`,
      metadata: { provider: 'mock' },
    };
  }

  async sendBatch(messages: EmailMessage[]): Promise<ChannelSendResult[]> {
    return Promise.all(messages.map(m => this.send(m)));
  }

  async validate(message: EmailMessage): Promise<ValidationResult> {
    const errors: string[] = [];
    
    if (!message.to) errors.push('Missing recipient');
    if (!message.subject) errors.push('Missing subject');
    if (!message.html && !message.text) errors.push('Missing content');
    
    // Basic email format validation
    const emailRegex = /^[^\s@]+@[^\s@]+\.[^\s@]+$/;
    if (message.to && !emailRegex.test(message.to)) {
      errors.push('Invalid email format');
    }

    return { valid: errors.length === 0, errors };
  }

  async healthCheck(): Promise<any> {
    return {
      healthy: true,
      latencyMs: 1,
      details: { 
        provider: 'mock',
        emailsSent: this.sentEmails.length,
      },
    };
  }

  getSentEmails(): EmailMessage[] {
    return this.sentEmails;
  }

  clear(): void {
    this.sentEmails = [];
  }
}

export class SendGridEmailProvider implements ChannelProvider {
  readonly channel = 'email';
  readonly name = 'sendgrid';
  
  private apiKey: string;
  private fromEmail: string;
  private fromName: string;

  constructor(apiKey: string, fromEmail: string, fromName: string) {
    this.apiKey = apiKey;
    this.fromEmail = fromEmail;
    this.fromName = fromName;
    console.warn('SendGridEmailProvider is a placeholder - install @sendgrid/mail for production use');
  }

  async send(message: EmailMessage): Promise<ChannelSendResult> {
    // In production:
    // const sgMail = require('@sendgrid/mail');
    // sgMail.setApiKey(this.apiKey);
    // await sgMail.send({
    //   to: message.to,
    //   from: { email: this.fromEmail, name: this.fromName },
    //   subject: message.subject,
    //   html: message.html,
    //   text: message.text,
    //   replyTo: message.replyTo,
    //   cc: message.cc,
    //   bcc: message.bcc,
    //   attachments: message.attachments,
    // });
    
    return {
      success: true,
      externalId: `sg_${Date.now()}`,
      metadata: { provider: 'sendgrid' },
    };
  }

  async sendBatch(messages: EmailMessage[]): Promise<ChannelSendResult[]> {
    // In production, use batch API
    return Promise.all(messages.map(m => this.send(m)));
  }

  async validate(message: EmailMessage): Promise<ValidationResult> {
    const errors: string[] = [];
    if (!message.to) errors.push('Missing recipient');
    if (!message.subject) errors.push('Missing subject');
    if (!message.html && !message.text) errors.push('Missing content');
    return { valid: errors.length === 0, errors };
  }

  async healthCheck(): Promise<any> {
    return { healthy: false, latencyMs: 0, details: { error: 'Not implemented' } };
  }
}

export class SMTPEmailProvider implements ChannelProvider {
  readonly channel = 'email';
  readonly name = 'smtp';
  
  private config: {
    host: string;
    port: number;
    secure: boolean;
    user: string;
    pass: string;
    fromEmail: string;
    fromName: string;
  };

  constructor(config: any) {
    this.config = config;
    console.warn('SMTPEmailProvider is a placeholder - install nodemailer for production use');
  }

  async send(message: EmailMessage): Promise<ChannelSendResult> {
    // In production with nodemailer:
    // const nodemailer = require('nodemailer');
    // const transporter = nodemailer.createTransport({
    //   host: this.config.host,
    //   port: this.config.port,
    //   secure: this.config.secure,
    //   auth: { user: this.config.user, pass: this.config.pass },
    // });
    // await transporter.sendMail({
    //   from: `"${this.config.fromName}" <${this.config.fromEmail}>`,
    //   to: message.to,
    //   subject: message.subject,
    //   html: message.html,
    //   text: message.text,
    //   attachments: message.attachments,
    // });
    
    return {
      success: true,
      externalId: `smtp_${Date.now()}`,
      metadata: { provider: 'smtp' },
    };
  }

  async sendBatch(messages: EmailMessage[]): Promise<ChannelSendResult[]> {
    return Promise.all(messages.map(m => this.send(m)));
  }

  async validate(message: EmailMessage): Promise<ValidationResult> {
    const errors: string[] = [];
    if (!message.to) errors.push('Missing recipient');
    if (!message.subject) errors.push('Missing subject');
    if (!message.html && !message.text) errors.push('Missing content');
    return { valid: errors.length === 0, errors };
  }

  async healthCheck(): Promise<any> {
    return { healthy: false, latencyMs: 0, details: { error: 'Not implemented' } };
  }
}