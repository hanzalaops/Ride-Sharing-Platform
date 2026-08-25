import {
  PaymentProvider,
  ProviderHealth,
  ChargeRequest,
  ChargeResult,
  RefundRequest,
  RefundResult,
  Customer,
  CustomerRequest,
  PaymentMethod,
  WebhookEvent,
  PaymentStatus,
  PaymentMethodType,
  RefundStatus,
  WalletTransactionType,
  TransactionType,
  MockProviderConfig,
} from '../types';
import { generateId, generateIdempotencyKey } from '../types';
import { randomInt, randomUUID } from 'crypto';

interface MockPayment extends ChargeResult {
  payment: {
    id: string;
    rideId: string;
    customerId: string;
    driverId?: string;
    amount: number;
    currency: string;
    platformFee: number;
    driverAmount: number;
    status: PaymentStatus;
    paymentMethodId?: string;
    paymentMethodType: PaymentMethodType;
    externalTransactionId?: string;
    idempotencyKey: string;
    description: string;
    metadata: Record<string, string>;
    processedAt?: Date;
    failedAt?: Date;
    failureReason?: string;
    refundedAt?: Date;
    refundedAmount: number;
    createdAt: Date;
    updatedAt: Date;
  };
}

interface MockRefund {
  id: string;
  paymentId: string;
  amount: number;
  reason: string;
  status: RefundStatus;
  externalRefundId?: string;
  processedAt?: Date;
  createdAt: Date;
  updatedAt: Date;
}

interface MockCustomer extends Customer {
  paymentMethods: Map<string, PaymentMethod>;
}

interface MockWallet {
  id: string;
  customerId: string;
  balance: number;
  currency: string;
  createdAt: Date;
  updatedAt: Date;
}

export class MockProvider implements PaymentProvider {
  readonly name = 'mock';
  
  private config: MockProviderConfig;
  private payments: Map<string, MockPayment> = new Map();
  private refunds: Map<string, MockRefund> = new Map();
  private customers: Map<string, MockCustomer> = new Map();
  private wallets: Map<string, MockWallet> = new Map();
  private idempotencyKeys: Map<string, string> = new Map(); // key -> paymentId
  
  // Failure injection
  private failureMode?: keyof MockProviderConfig['failureModes'];
  private failureActive = false;

  constructor(config: MockProviderConfig) {
    this.config = config;
    this.seedData();
  }

  private seedData(): void {
    // Create a default customer with wallet
    const customerId = 'customer-default';
    this.customers.set(customerId, {
      id: customerId,
      email: 'demo@rideshare.com',
      name: 'Demo User',
      metadata: {},
      createdAt: new Date(),
      updatedAt: new Date(),
      paymentMethods: new Map(),
    });
    
    this.wallets.set(customerId, {
      id: `wallet-${customerId}`,
      customerId,
      balance: 100000, // $1000.00
      currency: 'USD',
      createdAt: new Date(),
      updatedAt: new Date(),
    });
  }

  // ============================================
  // Core Payment Operations
  // ============================================

  async charge(request: ChargeRequest): Promise<ChargeResult> {
    // Check idempotency
    if (this.idempotencyKeys.has(request.idempotencyKey)) {
      const existingPaymentId = this.idempotencyKeys.get(request.idempotencyKey)!;
      const existing = this.payments.get(existingPaymentId);
      if (existing) {
        return { payment: existing.payment };
      }
    }

    // Simulate latency
    await this.simulateLatency();

    // Check failure injection
    const failureResult = this.maybeFail();
    if (failureResult) {
      return failureResult;
    }

    // Calculate fees
    const platformFee = Math.round(request.amount * 0.20); // 20%
    const driverAmount = request.amount - platformFee;

    // Create payment
    const paymentId = generateId();
    const payment: MockPayment = {
      id: paymentId,
      rideId: request.rideId,
      customerId: request.customerId,
      driverId: request.driverId,
      amount: request.amount,
      currency: request.currency,
      platformFee,
      driverAmount,
      status: PaymentStatus.COMPLETED,
      paymentMethodId: request.paymentMethodId,
      paymentMethodType: request.paymentMethodType,
      externalTransactionId: `mock_txn_${generateId()}`,
      idempotencyKey: request.idempotencyKey,
      description: request.description,
      metadata: request.metadata || {},
      processedAt: new Date(),
      createdAt: new Date(),
      updatedAt: new Date(),
      refundedAmount: 0,
    };

    this.payments.set(paymentId, payment);
    this.idempotencyKeys.set(request.idempotencyKey, paymentId);

    // Update wallet if wallet payment
    if (request.paymentMethodType === PaymentMethodType.WALLET) {
      await this.debitWallet(request.customerId, request.amount, `Payment for ride ${request.rideId}`, paymentId);
    }

    return { payment: payment };
  }

  async refund(request: RefundRequest): Promise<RefundResult> {
    const payment = this.payments.get(request.paymentId);
    if (!payment) {
      throw new Error(`Payment not found: ${request.paymentId}`);
    }

    if (payment.status !== PaymentStatus.COMPLETED) {
      throw new Error(`Cannot refund payment with status: ${payment.status}`);
    }

    // Check if already refunded
    const existingRefund = Array.from(this.refunds.values()).find(r => r.paymentId === request.paymentId);
    if (existingRefund && existingRefund.status === RefundStatus.COMPLETED) {
      // Return existing refund for idempotency
      return { refund: existingRefund, payment: payment };
    }

    const refundAmount = request.amount || payment.amount - payment.refundedAmount;
    const maxRefundable = payment.amount - payment.refundedAmount;
    
    if (refundAmount > maxRefundable) {
      throw new Error(`Refund amount exceeds refundable amount: ${maxRefundable}`);
    }

    await this.simulateLatency();

    const refundId = generateId();
    const refund: MockRefund = {
      id: refundId,
      paymentId: request.paymentId,
      amount: refundAmount,
      reason: request.reason,
      status: RefundStatus.COMPLETED,
      externalRefundId: `mock_refund_${generateId()}`,
      processedAt: new Date(),
      createdAt: new Date(),
      updatedAt: new Date(),
    };

    this.refunds.set(refundId, refund);

    // Update payment
    payment.refundedAmount += refundAmount;
    payment.status = payment.refundedAmount >= payment.amount 
      ? PaymentStatus.REFUNDED 
      : PaymentStatus.PARTIALLY_REFUNDED;
    payment.refundedAt = new Date();
    payment.updatedAt = new Date();

    // Credit wallet if wallet payment
    if (payment.paymentMethodType === PaymentMethodType.WALLET) {
      await this.creditWallet(payment.customerId, refundAmount, `Refund for payment ${payment.id}`, refundId);
    }

    return { refund, payment };
  }

  // ============================================
  // Customer Management
  // ============================================

  async createCustomer(request: CustomerRequest): Promise<Customer> {
    const customerId = generateId();
    const customer: MockCustomer = {
      id: customerId,
      email: request.email,
      name: request.name,
      phone: request.phone,
      metadata: request.metadata || {},
      createdAt: new Date(),
      updatedAt: new Date(),
      paymentMethods: new Map(),
    };

    this.customers.set(customerId, customer);
    
    // Create wallet
    this.wallets.set(customerId, {
      id: `wallet-${customerId}`,
      customerId,
      balance: 0,
      currency: 'USD',
      createdAt: new Date(),
      updatedAt: new Date(),
    });

    return customer;
  }

  async getCustomer(customerId: string): Promise<Customer | null> {
    return this.customers.get(customerId) || null;
  }

  async updateCustomer(customerId: string, data: Partial<CustomerRequest>): Promise<Customer> {
    const customer = this.customers.get(customerId);
    if (!customer) {
      throw new Error(`Customer not found: ${customerId}`);
    }

    Object.assign(customer, data, { updatedAt: new Date() });
    return customer;
  }

  // ============================================
  // Payment Methods
  // ============================================

  async attachPaymentMethod(customerId: string, paymentMethodId: string): Promise<PaymentMethod> {
    const customer = this.customers.get(customerId);
    if (!customer) {
      throw new Error(`Customer not found: ${customerId}`);
    }

    const paymentMethod: PaymentMethod = {
      id: paymentMethodId,
      customerId,
      type: PaymentMethodType.CARD,
      provider: 'mock',
      providerToken: `tok_${generateId()}`,
      last4: String(randomInt(1000, 9999)),
      brand: 'Visa',
      expiryMonth: 12,
      expiryYear: new Date().getFullYear() + 3,
      isDefault: customer.paymentMethods.size === 0,
      createdAt: new Date(),
      updatedAt: new Date(),
    };

    customer.paymentMethods.set(paymentMethodId, paymentMethod);
    return paymentMethod;
  }

  async detachPaymentMethod(customerId: string, paymentMethodId: string): Promise<void> {
    const customer = this.customers.get(customerId);
    if (!customer) {
      throw new Error(`Customer not found: ${customerId}`);
    }
    customer.paymentMethods.delete(paymentMethodId);
  }

  async getPaymentMethods(customerId: string): Promise<PaymentMethod[]> {
    const customer = this.customers.get(customerId);
    if (!customer) {
      throw new Error(`Customer not found: ${customerId}`);
    }
    return Array.from(customer.paymentMethods.values());
  }

  // ============================================
  // Webhooks
  // ============================================

  async parseWebhook(payload: Buffer, signature: string): Promise<WebhookEvent> {
    // Mock implementation - just parse JSON
    try {
      const event = JSON.parse(payload.toString());
      return event as WebhookEvent;
    } catch {
      throw new Error('Invalid webhook payload');
    }
  }

  constructWebhookResponse(event: WebhookEvent): { body: string; headers: Record<string, string> } {
    return {
      body: JSON.stringify({ received: true }),
      headers: { 'Content-Type': 'application/json' },
    };
  }

  // ============================================
  // Health Check
  // ============================================

  async healthCheck(): Promise<ProviderHealth> {
    return {
      healthy: true,
      latencyMs: this.config.latencyMs,
      details: {
        payments: this.payments.size,
        refunds: this.refunds.size,
        customers: this.customers.size,
        wallets: this.wallets.size,
      },
    };
  }

  // ============================================
  // Wallet Operations
  // ============================================

  async getWallet(customerId: string) {
    return this.wallets.get(customerId);
  }

  async debitWallet(customerId: string, amount: number, description: string, referenceId: string): Promise<void> {
    const wallet = this.wallets.get(customerId);
    if (!wallet) {
      throw new Error(`Wallet not found for customer: ${customerId}`);
    }

    if (wallet.balance < amount) {
      throw new Error('Insufficient funds');
    }

    wallet.balance -= amount;
    wallet.updatedAt = new Date();

    // Record transaction
    // In real implementation, would store in transaction table
  }

  async creditWallet(customerId: string, amount: number, description: string, referenceId: string): Promise<void> {
    const wallet = this.wallets.get(customerId);
    if (!wallet) {
      throw new Error(`Wallet not found for customer: ${customerId}`);
    }

    wallet.balance += amount;
    wallet.updatedAt = new Date();
  }

  // ============================================
  // Failure Injection
  // ============================================

  private maybeFail(): ChargeResult | null {
    if (!this.failureActive || !this.failureMode) {
      return null;
    }

    const paymentId = generateId();
    const failureReason = this.failureMode;

    // Map failure mode to payment status
    const statusMap: Record<string, PaymentStatus> = {
      [SimulatorFailureMode.INSUFFICIENT_FUNDS]: PaymentStatus.FAILED,
      [SimulatorFailureMode.CARD_DECLINED]: PaymentStatus.FAILED,
      [SimulatorFailureMode.NETWORK_ERROR]: PaymentStatus.FAILED,
      [SimulatorFailureMode.EXPIRED_CARD]: PaymentStatus.FAILED,
      [SimulatorFailureMode.FRAUD_SUSPECTED]: PaymentStatus.FAILED,
    };

    const payment: MockPayment = {
      id: paymentId,
      rideId: '',
      customerId: '',
      amount: 0,
      currency: 'USD',
      platformFee: 0,
      driverAmount: 0,
      status: failureReason === SimulatorFailureMode.INSUFFICIENT_FUNDS ? PaymentStatus.FAILED : PaymentStatus.FAILED,
      idempotencyKey: '',
      description: '',
      metadata: {},
      failedAt: new Date(),
      failureReason,
      createdAt: new Date(),
      updatedAt: new Date(),
      refundedAmount: 0,
    };

    this.payments.set(paymentId, payment);

    return { payment };
  }

  private async simulateLatency(): Promise<void> {
    const latency = this.config.latencyMs + Math.random() * 50;
    await new Promise(resolve => setTimeout(resolve, latency));
  }

  // ============================================
  // Simulator Controls
  // ============================================

  setFailureMode(mode?: keyof MockProviderConfig['failureModes']) {
    this.failureMode = mode;
    this.failureActive = !!mode;
  }

  getFailureMode() {
    return this.failureMode;
  }

  isFailureActive() {
    return this.failureActive;
  }

  getConfig(): MockProviderConfig {
    return { ...this.config };
  }

  updateConfig(config: Partial<MockProviderConfig>) {
    this.config = { ...this.config, ...config };
  }

  // ============================================
  // Simulator Data Access
  // ============================================

  getAllPayments() {
    return Array.from(this.payments.values());
  }

  getAllRefunds() {
    return Array.from(this.refunds.values());
  }

  getAllCustomers() {
    return Array.from(this.customers.values());
  }

  getAllWallets() {
    return Array.from(this.wallets.values());
  }

  getPaymentById(id: string) {
    return this.payments.get(id);
  }

  getRefundById(id: string) {
    return this.refunds.get(id);
  }

  getCustomerById(id: string) {
    return this.customers.get(id);
  }

  getWalletByCustomerId(customerId: string) {
    return this.wallets.get(customerId);
  }

  // Reset for testing
  reset() {
    this.payments.clear();
    this.refunds.clear();
    this.customers.clear();
    this.wallets.clear();
    this.idempotencyKeys.clear();
    this.seedData();
    this.failureMode = undefined;
    this.failureActive = false;
  }
}