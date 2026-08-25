import { ChannelProvider } from '../types';
import { MockEmailProvider, SendGridEmailProvider, SMTPEmailProvider } from './email';
import { MockSMSProvider, TwilioSMSProvider } from './sms';
import { MockPushProvider, FirebasePushProvider, APNSPushProvider } from './push';
import { InAppProvider } from './in_app';
import { ChannelProvider as ChannelProviderType, NotificationChannel, ProviderHealth } from '../types';

export class ChannelFactory {
  private providers: Map<NotificationChannel, ChannelProviderType> = new Map();

  constructor(config: any) {
    // Email providers
    if (config.notification.email.enabled) {
      switch (config.notification.email.provider) {
        case 'sendgrid':
          this.providers.set('email', new SendGridEmailProvider(
            config.notification.email.sendgrid.apiKey!,
            config.notification.email.sendgrid.fromEmail,
            config.notification.email.sendgrid.fromName
          ));
          break;
        case 'smtp':
          this.providers.set('email', new SMTPEmailProvider(config.notification.email.smtp));
          break;
        case 'mock':
        default:
          this.providers.set('email', new MockEmailProvider());
          break;
      }
    } else {
      this.providers.set('email', new MockEmailProvider());
    }

    // SMS providers
    if (config.notification.sms.enabled) {
      switch (config.notification.sms.provider) {
        case 'twilio':
          this.providers.set('sms', new TwilioSMSProvider(config.notification.sms.twilio));
          break;
        case 'mock':
        default:
          this.providers.set('sms', new MockSMSProvider());
          break;
      }
    } else {
      this.providers.set('sms', new MockSMSProvider());
    }

    // Push providers
    if (config.notification.push.enabled) {
      switch (config.notification.push.provider) {
        case 'firebase':
          this.providers.set('push', new (require('./push').FirebasePushProvider)(config.notification.push.firebase));
          break;
        case 'apns':
          this.providers.set('push', new (require('./push').APNSPushProvider)(config.notification.push.apns));
          break;
        case 'mock':
        default:
          this.providers.set('push', new MockPushProvider());
          break;
      }
    } else {
      this.providers.set('push', new MockPushProvider());
    }

    // In-app (always available)
    this.providers.set('in_app', new InAppProvider());
  }

  getProvider(channel: NotificationChannel): ChannelProviderType {
    const provider = this.providers.get(channel);
    if (!provider) {
      throw new Error(`No provider configured for channel: ${channel}`);
    }
    return provider;
  }

  getAllProviders(): ChannelProviderType[] {
    return Array.from(this.providers.values());
  }

  async healthCheckAll(): Promise<Record<string, any>> {
    const results: Record<string, any> = {};
    for (const [channel, provider] of this.providers) {
      try {
        results[channel] = await provider.healthCheck();
      } catch (error: any) {
        results[channel] = { healthy: false, error: error.message };
      }
    }
    return results;
  }
}