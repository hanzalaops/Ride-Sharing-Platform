import { z } from 'zod';

// ============================================
// Core Enums
// ============================================

export enum PaymentStatus {
  PENDING = 'pending',
  PROCESSING = 'processing',
  COMPLETED = 'completed',
  FAILED = 'failed',
  REFUNDED = 'refunded',
  PARTIALLY_REFUNDED = 'partially_refunded',
  CANCELLED = 'cancelled',
}

export enum PaymentMethodType {
  CARD = 'card',
  WALLET = 'wallet',
  CASH = 'cash',
  BANK_TRANSFER = 'bank_transfer',
}

export enum RefundStatus {
  PENDING = 'pending',
  PROCESSING = 'processing',
  COMPLETED = 'completed',
  FAILED = 'failed',
}

export enum TransactionType {
  CHARGE = 'charge',
  REFUND = 'refund',
  PAYOUT = 'payout',
  ADJUSTMENT = 'adjustment',
  FEE = 'fee',
  TOP_UP = 'top_up',
}

export enum WalletTransactionType {
  TOP_UP = 'top_up',
  PAYMENT = 'payment',
  REFUND = 'refund',
  BONUS = 'bonus',
  ADJUSTMENT = 'adjustment',
  PAYOUT = 'payout',
}

export enum WebhookEventType {
  PAYMENT_SUCCEEDED = 'payment.succeeded',
  PAYMENT_FAILED = 'payment.failed',
  REFUND_SUCCEEDED = 'refund.succeeded',
  REFUND_FAILED = 'refund.failed',
  PAYOUT_SUCCEEDED = 'payout.succeeded',
  PAYOUT_FAILED = 'payout.failed',
  WALLET_TOP_UP = 'wallet.top_up',
}

export enum SimulatorFailureMode {
  INSUFFICIENT_FUNDS = 'insufficient_funds',
  CARD_DECLINED = 'card_declined',
  NETWORK_ERROR = 'network_error',
  EXPIRED_CARD = 'expired_card',
  FRAUD_SUSPECTED = 'fraud_suspected',
}

// ============================================
// Core Models
// ============================================

export interface UUID {
  toString(): string;
}

export function generateId(): string {
  return crypto.randomUUID();
}

export function generateIdempotencyKey(): string {
  return `idem_${Date.now()}_${Math.random().toString(36).substring(2, 15)}`;
}

// ============================================
// Payment Models
// ============================================

export interface Payment {
  id: string;
  rideId: string;
  customerId: string;
  driverId?: string;
  amount: number; // in cents
  currency: string;
  platformFee: number; // in cents
  driverAmount: number; // in cents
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
}

export interface ChargeRequest {
  rideId: string;
  customerId: string;
  driverId?: string;
  amount: number;
  currency: string;
  paymentMethodId?: string;
  paymentMethodType: PaymentMethodType;
  idempotencyKey: string;
  description: string;
  metadata?: Record<string, string>;
}

export interface ChargeResult {
  payment: Payment;
  externalTransactionId?: string;
}

export interface RefundRequest {
  paymentId: string;
  amount?: number; // partial refund if specified
  reason: string;
  idempotencyKey: string;
}

export interface RefundResult {
  refund: Refund;
  payment: Payment;
}

export interface Refund {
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

// ============================================
// Customer & Payment Method
// ============================================

export interface Customer {
  id: string;
  email: string;
  name?: string;
  phone?: string;
  metadata: Record<string, string>;
  createdAt: Date;
  updatedAt: Date;
}

export interface CustomerRequest {
  email: string;
  name?: string;
  phone?: string;
  metadata?: Record<string, string>;
}

export interface PaymentMethod {
  id: string;
  customerId: string;
  type: PaymentMethodType;
  provider: string; // stripe, mock, etc.
  providerToken: string; // encrypted/tokenized
  last4: string;
  brand: string;
  expiryMonth: number;
  expiryYear: number;
  isDefault: boolean;
  nickname?: string;
  createdAt: Date;
  updatedAt: Date;
}

// ============================================
// Wallet Models
// ============================================

export interface Wallet {
  id: string;
  customerId: string;
  balance: number; // in cents
  currency: string;
  createdAt: Date;
  updatedAt: Date;
}

export interface WalletTransaction {
  id: string;
  walletId: string;
  type: WalletTransactionType;
  amount: number; // in cents (positive = credit, negative = debit)
  balanceBefore: number;
  balanceAfter: number;
  description: string;
  referenceId?: string;
  createdAt: Date;
}

export interface TopUpRequest {
  customerId: string;
  amount: number;
  currency: string;
  paymentMethodId: string;
  idempotencyKey: string;
}

export interface Payout {
  id: string;
  driverId: string;
  amount: number;
  currency: string;
  status: RefundStatus; // reuse status enum
  periodStart: Date;
  periodEnd: Date;
  rideCount: number;
  externalPayoutId?: string;
  processedAt?: Date;
  createdAt: Date;
  updatedAt: Date;
}

export interface CreatePayoutRequest {
  driverId: string;
  periodStart: Date;
  periodEnd: Date;
  rideIds: string[];
}

// ============================================
// Transaction Models
// ============================================

export interface Transaction {
  id: string;
  paymentId?: string;
  walletId?: string;
  type: TransactionType;
  amount: number;
  currency: string;
  status: PaymentStatus;
  description: string;
  metadata: Record<string, string>;
  processedAt?: Date;
  createdAt: Date;
}

// ============================================
// Webhook Models
// ============================================

export interface WebhookEvent {
  id: string;
  eventType: WebhookEventType;
  payload: Record<string, unknown>;
  targetUrl: string;
  status: WebhookStatus;
  attemptCount: number;
  lastAttemptAt?: Date;
  lastResponseCode?: number;
  lastResponseBody?: string;
  nextRetryAt?: Date;
  createdAt: Date;
  updatedAt: Date;
}

export enum WebhookStatus {
  PENDING = 'pending',
  DELIVERED = 'delivered',
  FAILED = 'failed',
  ABANDONED = 'abandoned',
}

// ============================================
// Provider Interface
// ============================================

export interface PaymentProvider {
  readonly name: string;
  
  // Core payment operations
  charge(request: ChargeRequest): Promise<ChargeResult>;
  refund(request: RefundRequest): Promise<RefundResult>;
  
  // Customer management
  createCustomer(request: CustomerRequest): Promise<Customer>;
  getCustomer(customerId: string): Promise<Customer | null>;
  updateCustomer(customerId: string, data: Partial<CustomerRequest>): Promise<Customer>;
  
  // Payment methods
  attachPaymentMethod(customerId: string, paymentMethodId: string): Promise<PaymentMethod>;
  detachPaymentMethod(customerId: string, paymentMethodId: string): Promise<void>;
  getPaymentMethods(customerId: string): Promise<PaymentMethod[]>;
  
  // Webhooks
  parseWebhook(payload: Buffer, signature: string): Promise<WebhookEvent>;
  constructWebhookResponse(event: WebhookEvent): { body: string; headers: Record<string, string> };
  
  // Health
  healthCheck(): Promise<ProviderHealth>;
}

export interface ProviderHealth {
  healthy: boolean;
  latencyMs: number;
  details?: Record<string, unknown>;
}

// ============================================
// Configuration Types
// ============================================

export interface MockProviderConfig {
  successRate: number;
  latencyMs: number;
  failureModes: SimulatorFailureMode[];
}

export interface StripeProviderConfig {
  apiKey: string;
  webhookSecret: string;
  testMode: boolean;
}

export interface PaymentProviderConfig {
  provider: 'mock' | 'stripe' | 'sandbox';
  defaultCurrency: string;
  platformFeePercent: number;
  minAmount: number;
  maxAmount: number;
  refundWindowDays: number;
  mock: MockProviderConfig;
  stripe: StripeProviderConfig;
}

// ============================================
// Zod Schemas for Validation
// ============================================

export const ChargeRequestSchema = z.object({
  rideId: z.string().uuid(),
  customerId: z.string().uuid(),
  driverId: z.string().uuid().optional(),
  amount: z.number().int().positive(),
  currency: z.string().length(3).default('USD'),
  paymentMethodId: z.string().optional(),
  paymentMethodType: z.nativeEnum(PaymentMethodType),
  idempotencyKey: z.string().min(1),
  description: z.string().min(1),
  metadata: z.record(z.string()).optional(),
});

export const RefundRequestSchema = z.object({
  paymentId: z.string().uuid(),
  amount: z.number().int().positive().optional(),
  reason: z.string().min(1),
  idempotencyKey: z.string().min(1),
});

export const TopUpRequestSchema = z.object({
  customerId: z.string().uuid(),
  amount: z.number().int().positive(),
  currency: z.string().length(3).default('USD'),
  paymentMethodId: z.string().uuid(),
  idempotencyKey: z.string().min(1),
});

export const CreatePayoutRequestSchema = z.object({
  driverId: z.string().uuid(),
  periodStart: z.date(),
  periodEnd: z.date(),
  rideIds: z.array(z.string().uuid()),
});