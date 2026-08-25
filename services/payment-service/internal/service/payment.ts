import {
  PaymentProvider,
  Payment,
  ChargeRequest,
  ChargeResult,
  RefundRequest,
  RefundResult,
  Customer,
  CustomerRequest,
  Wallet,
  WalletTransaction,
  TopUpRequest,
  Payout,
  CreatePayoutRequest,
  Transaction,
  TransactionType,
  WalletTransactionType,
  PaymentStatus,
  PaymentMethodType,
  RefundStatus,
  PaymentProviderConfig,
} from '../types';
import { ProviderFactory } from '../provider';
import { generateId, generateIdempotencyKey } from '../types';

export interface PaymentService {
  // Core payments
  processPayment(request: ChargeRequest): Promise<ChargeResult>;
  refundPayment(request: RefundRequest): Promise<RefundResult>;
  getPayment(paymentId: string): Promise<Payment | null>;
  getPaymentsByRide(rideId: string): Promise<Payment[]>;
  getPaymentsByCustomer(customerId: string): Promise<Payment[]>;

  // Wallets
  getWallet(customerId: string): Promise<Wallet | null>;
  topUpWallet(request: TopUpRequest): Promise<WalletTransaction>;
  getWalletTransactions(customerId: string, limit?: number): Promise<WalletTransaction[]>;

  // Payouts
  createPayout(request: CreatePayoutRequest): Promise<Payout>;
  getPayout(payoutId: string): Promise<Payout | null>;
  getPayoutsByDriver(driverId: string): Promise<Payout[]>;

  // Customers
  createCustomer(request: CustomerRequest): Promise<Customer>;
  getCustomer(customerId: string): Promise<Customer | null>;

  // Webhooks
  handleWebhook(payload: Buffer, signature: string): Promise<void>;

  // Admin / Simulator
  getProvider(): PaymentProvider;
  getProviderHealth(): Promise<any>;
}

export class PaymentServiceImpl implements PaymentService {
  private provider: PaymentProvider;
  private config: PaymentProviderConfig;

  // In-memory stores for demo (replace with database in production)
  private payments: Map<string, Payment> = new Map();
  private refunds: Map<string, any> = new Map();
  private customers: Map<string, Customer> = new Map();
  private wallets: Map<string, Wallet> = new Map();
  private walletTransactions: Map<string, WalletTransaction> = new Map();
  private payouts: Map<string, Payout> = new Map();
  private transactions: Map<string, Transaction> = new Map();

  constructor(config: PaymentProviderConfig) {
    this.config = config;
    this.provider = ProviderFactory.create(config);
  }

  // ============================================
  // Core Payments
  // ============================================

  async processPayment(request: ChargeRequest): Promise<ChargeResult> {
    // Validate amount
    if (request.amount < this.config.minAmount || request.amount > this.config.maxAmount) {
      throw new Error(`Amount must be between ${this.config.minAmount} and ${this.config.maxAmount} cents`);
    }

    // Check idempotency
    const existingPayment = this.payments.get(request.idempotencyKey);
    if (existingPayment) {
      return { payment: existingPayment };
    }

    // Process through provider
    const result = await this.provider.charge(request);
    
    // Store payment
    this.payments.set(result.payment.id, result.payment);
    this.payments.set(request.idempotencyKey, result.payment); // For idempotency lookup

    // Record transaction
    await this.recordTransaction({
      paymentId: result.payment.id,
      type: TransactionType.CHARGE,
      amount: result.payment.amount,
      currency: result.payment.currency,
      status: result.payment.status,
      description: `Charge for ride ${request.rideId}`,
      metadata: { rideId: request.rideId, customerId: request.customerId },
    });

    // Publish event to NATS (in real implementation)
    // await this.publishEvent('payments.process', { ... });

    return result;
  }

  async refundPayment(request: RefundRequest): Promise<RefundResult> {
    const payment = this.payments.get(request.paymentId);
    if (!payment) {
      throw new Error(`Payment not found: ${request.paymentId}`);
    }

    // Check refund window
    const daysSincePayment = (Date.now() - payment.createdAt.getTime()) / (1000 * 60 * 60 * 24);
    if (daysSincePayment > this.config.refundWindowDays) {
      throw new Error(`Refund window expired (${this.config.refundWindowDays} days)`);
    }

    const maxRefundable = payment.amount - payment.refundedAmount;
    const refundAmount = request.amount || maxRefundable;

    if (refundAmount > maxRefundable) {
      throw new Error(`Refund amount exceeds refundable amount: ${maxRefundable}`);
    }

    const result = await this.provider.refund(request);
    
    // Update payment
    payment.refundedAmount += refundAmount;
    payment.status = payment.refundedAmount >= payment.amount 
      ? PaymentStatus.REFUNDED 
      : PaymentStatus.PARTIALLY_REFUNDED;
    payment.refundedAt = new Date();
    payment.updatedAt = new Date();
    this.payments.set(payment.id, payment);

    // Store refund
    this.refunds.set(result.refund.id, result.refund);

    // Record transaction
    await this.recordTransaction({
      paymentId: payment.id,
      type: TransactionType.REFUND,
      amount: -refundAmount,
      currency: payment.currency,
      status: PaymentStatus.COMPLETED,
      description: `Refund for payment ${payment.id}: ${request.reason}`,
      metadata: { paymentId: payment.id, reason: request.reason },
    });

    // Credit wallet if applicable
    if (payment.paymentMethodType === PaymentMethodType.WALLET) {
      await this.creditWallet(payment.customerId, refundAmount, `Refund for payment ${payment.id}`, result.refund.id);
    }

    return result;
  }

  async getPayment(paymentId: string): Promise<Payment | null> {
    return this.payments.get(paymentId) || null;
  }

  async getPaymentsByRide(rideId: string): Promise<Payment[]> {
    return Array.from(this.payments.values()).filter(p => p.rideId === rideId);
  }

  async getPaymentsByCustomer(customerId: string): Promise<Payment[]> {
    return Array.from(this.payments.values()).filter(p => p.customerId === customerId);
  }

  // ============================================
  // Wallets
  // ============================================

  async getWallet(customerId: string): Promise<Wallet | null> {
    return this.wallets.get(customerId) || null;
  }

  async topUpWallet(request: TopUpRequest): Promise<WalletTransaction> {
    // Check idempotency
    if (this.walletTransactions.has(request.idempotencyKey)) {
      return this.walletTransactions.get(request.idempotencyKey)!;
    }

    // Process payment through provider
    const chargeRequest: ChargeRequest = {
      rideId: `topup-${generateId()}`,
      customerId: request.customerId,
      amount: request.amount,
      currency: request.currency,
      paymentMethodId: request.paymentMethodId,
      paymentMethodType: PaymentMethodType.CARD,
      idempotencyKey: request.idempotencyKey,
      description: `Wallet top-up for customer ${request.customerId}`,
    };

    await this.provider.charge(chargeRequest);

    // Credit wallet
    const wallet = await this.getOrCreateWallet(request.customerId);
    const balanceBefore = wallet.balance;
    wallet.balance += request.amount;
    wallet.updatedAt = new Date();
    this.wallets.set(wallet.id, wallet);

    // Record wallet transaction
    const transaction: WalletTransaction = {
      id: generateId(),
      walletId: wallet.id,
      type: WalletTransactionType.TOP_UP,
      amount: request.amount,
      balanceBefore,
      balanceAfter: wallet.balance,
      description: 'Wallet top-up',
      referenceId: request.idempotencyKey,
      createdAt: new Date(),
    };

    this.walletTransactions.set(transaction.id, transaction);
    this.walletTransactions.set(request.idempotencyKey, transaction);

    // Record transaction
    await this.recordTransaction({
      walletId: wallet.id,
      type: TransactionType.TOP_UP,
      amount: request.amount,
      currency: request.currency,
      status: PaymentStatus.COMPLETED,
      description: 'Wallet top-up',
      metadata: { walletId: wallet.id },
    });

    return transaction;
  }

  async getWalletTransactions(customerId: string, limit = 50): Promise<WalletTransaction[]> {
    const wallet = await this.getWallet(customerId);
    if (!wallet) return [];

    return Array.from(this.walletTransactions.values())
      .filter(t => t.walletId === wallet.id)
      .sort((a, b) => b.createdAt.getTime() - a.createdAt.getTime())
      .slice(0, limit);
  }

  // ============================================
  // Payouts
  // ============================================

  async createPayout(request: CreatePayoutRequest): Promise<Payout> {
    // Calculate total amount from ride payments
    let totalAmount = 0;
    let totalPlatformFee = 0;
    let totalDriverAmount = 0;

    for (const rideId of request.rideIds) {
      const payments = await this.getPaymentsByRide(rideId);
      const completedPayment = payments.find(p => p.status === PaymentStatus.COMPLETED);
      if (completedPayment) {
        totalAmount += completedPayment.amount;
        totalPlatformFee += completedPayment.platformFee;
        totalDriverAmount += completedPayment.driverAmount;
      }
    }

    const payout: Payout = {
      id: generateId(),
      driverId: request.driverId,
      amount: totalDriverAmount,
      currency: this.config.defaultCurrency,
      status: RefundStatus.PENDING,
      periodStart: request.periodStart,
      periodEnd: request.periodEnd,
      rideCount: request.rideIds.length,
      createdAt: new Date(),
      updatedAt: new Date(),
    };

    this.payouts.set(payout.id, payout);

    // In production: trigger async payout to driver's bank account
    // For now, mark as completed
    payout.status = RefundStatus.COMPLETED;
    payout.processedAt = new Date();
    payout.externalPayoutId = `po_${generateId()}`;
    this.payouts.set(payout.id, payout);

    // Record transaction
    await this.recordTransaction({
      type: TransactionType.PAYOUT,
      amount: payout.amount,
      currency: payout.currency,
      status: PaymentStatus.COMPLETED,
      description: `Payout for driver ${request.driverId} (${payout.rideCount} rides)`,
      metadata: { driverId: request.driverId, rideIds: request.rideIds },
    });

    return payout;
  }

  async getPayout(payoutId: string): Promise<Payout | null> {
    return this.payouts.get(payoutId) || null;
  }

  async getPayoutsByDriver(driverId: string): Promise<Payout[]> {
    return Array.from(this.payouts.values()).filter(p => p.driverId === driverId);
  }

  // ============================================
  // Customers
  // ============================================

  async createCustomer(request: CustomerRequest): Promise<Customer> {
    return this.provider.createCustomer(request);
  }

  async getCustomer(customerId: string): Promise<Customer | null> {
    return this.provider.getCustomer(customerId);
  }

  // ============================================
  // Webhooks
  // ============================================

  async handleWebhook(payload: Buffer, signature: string): Promise<void> {
    const event = await this.provider.parseWebhook(payload, signature);
    
    // Process event based on type
    switch (event.eventType) {
      case 'payment_intent.succeeded':
        // Handle successful payment
        break;
      case 'payment_intent.payment_failed':
        // Handle failed payment
        break;
      case 'charge.refunded':
        // Handle refund
        break;
      // ... handle other event types
    }

    // In production: store webhook event for audit
  }

  // ============================================
  // Admin / Simulator
  // ============================================

  getProvider(): PaymentProvider {
    return this.provider;
  }

  async getProviderHealth(): Promise<any> {
    return this.provider.healthCheck();
  }

  // ============================================
  // Private Helpers
  // ============================================

  private async getOrCreateWallet(customerId: string): Promise<Wallet> {
    let wallet = this.wallets.get(customerId);
    if (!wallet) {
      wallet = {
        id: `wallet-${customerId}`,
        customerId,
        balance: 0,
        currency: this.config.defaultCurrency,
        createdAt: new Date(),
        updatedAt: new Date(),
      };
      this.wallets.set(customerId, wallet);
    }
    return wallet;
  }

  private async creditWallet(customerId: string, amount: number, description: string, referenceId: string): Promise<void> {
    const wallet = await this.getOrCreateWallet(customerId);
    const balanceBefore = wallet.balance;
    wallet.balance += amount;
    wallet.updatedAt = new Date();

    const transaction: WalletTransaction = {
      id: generateId(),
      walletId: wallet.id,
      type: WalletTransactionType.REFUND,
      amount,
      balanceBefore,
      balanceAfter: wallet.balance,
      description,
      referenceId,
      createdAt: new Date(),
    };

    this.walletTransactions.set(transaction.id, transaction);
  }

  private async recordTransaction(data: Partial<Transaction> & { paymentId?: string; walletId?: string }): Promise<Transaction> {
    const transaction: Transaction = {
      id: generateId(),
      paymentId: data.paymentId,
      walletId: data.walletId,
      type: data.type || TransactionType.ADJUSTMENT,
      amount: data.amount || 0,
      currency: data.currency || this.config.defaultCurrency,
      status: data.status || PaymentStatus.COMPLETED,
      description: data.description || '',
      metadata: data.metadata || {},
      processedAt: new Date(),
      createdAt: new Date(),
    };

    this.transactions.set(transaction.id, transaction);
    return transaction;
  }

  // For testing/admin
  getAllPayments() { return Array.from(this.payments.values()); }
  getAllWallets() { return Array.from(this.wallets.values()); }
  getAllPayouts() { return Array.from(this.payouts.values()); }
  getAllTransactions() { return Array.from(this.transactions.values()); }
  
  // Reset for testing
  reset() {
    this.payments.clear();
    this.refunds.clear();
    this.customers.clear();
    this.wallets.clear();
    this.walletTransactions.clear();
    this.payouts.clear();
    this.transactions.clear();
  }
}