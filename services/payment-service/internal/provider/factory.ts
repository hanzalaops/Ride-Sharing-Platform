import { PaymentProvider, PaymentProviderConfig, MockProviderConfig, StripeProviderConfig } from '../types';
import { MockProvider } from './mock';
import { StripeProvider } from './stripe';

export class ProviderFactory {
  private static instance: PaymentProvider | null = null;
  private static config: PaymentProviderConfig | null = null;

  static create(config: PaymentProviderConfig): PaymentProvider {
    this.config = config;

    switch (config.provider) {
      case 'mock':
        return new MockProvider(config.mock);
      
      case 'stripe':
      case 'sandbox':
        return new StripeProvider(config.stripe);
      
      default:
        throw new Error(`Unknown payment provider: ${config.provider}`);
    }
  }

  static getInstance(): PaymentProvider {
    if (!this.instance && this.config) {
      this.instance = this.create(this.config);
    }
    if (!this.instance) {
      throw new Error('Provider not initialized. Call create() first.');
    }
    return this.instance;
  }

  static reset(): void {
    this.instance = null;
    this.config = null;
  }

  static getConfig(): PaymentProviderConfig | null {
    return this.config;
  }
}