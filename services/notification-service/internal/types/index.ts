import { z } from 'zod';

// ============================================
// Core Enums
// ============================================

export enum NotificationChannel {
  EMAIL = 'email',
  SMS = 'sms',
  PUSH = 'push',
  IN_APP = 'in_app',
}

export enum NotificationStatus {
  PENDING = 'pending',
  QUEUED = 'queued',
  SENT = 'sent',
  DELIVERED = 'delivered',
  FAILED = 'failed',
  BOUNCED = 'bounced',
  OPENED = 'opened',
  CLICKED = 'clicked',
}

export enum NotificationPriority {
  LOW = 'low',
  NORMAL = 'normal',
  HIGH = 'high',
  URGENT = 'urgent',
}

export enum TemplateEngine {
  HANDLEBARS = 'handlebars',
  MJML = 'mjml',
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

// ============================================
// Notification Models
// ============================================

export interface Notification {
  id: string;
  userId: string;
  userType: 'customer' | 'driver';
  channel: NotificationChannel;
  templateId: string;
  subject?: string;
  content: string;
  data: Record<string, unknown>;
  status: NotificationStatus;
  priority: NotificationPriority;
  scheduledAt?: Date;
  sentAt?: Date;
  deliveredAt?: Date;
  failedAt?: Date;
  failureReason?: string;
  externalId?: string;
  metadata: Record<string, unknown>;
  createdAt: Date;
  updatedAt: Date;
}

export interface SendNotificationRequest {
  userId: string;
  userType: 'customer' | 'driver';
  channel?: NotificationChannel;
  templateId: string;
  subject?: string;
  data: Record<string, unknown>;
  priority?: NotificationPriority;
  scheduledAt?: Date;
  idempotencyKey?: string;
}

export interface NotificationPreferences {
  userId: string;
  userType: 'customer' | 'driver';
  email: boolean;
  sms: boolean;
  push: boolean;
  inApp: boolean;
  quietHoursStart?: string; // HH:mm
  quietHoursEnd?: string;   // HH:mm
  timezone: string;
  categories: Record<string, boolean>;
  createdAt: Date;
  updatedAt: Date;
}

export interface NotificationTemplate {
  id: string;
  name: string;
  channel: NotificationChannel;
  subject?: string;
  content: string;
  engine: TemplateEngine;
  variables: string[];
  locale: string;
  version: number;
  isActive: boolean;
  createdAt: Date;
  updatedAt: Date;
}

export interface BatchNotificationRequest {
  notifications: SendNotificationRequest[];
  batchId?: string;
}

export interface DeliveryReceipt {
  notificationId: string;
  channel: NotificationChannel;
  status: NotificationStatus;
  externalId?: string;
  deliveredAt?: Date;
  error?: string;
}

// ============================================
// Template Models
// ============================================

export interface TemplateRenderRequest {
  templateId: string;
  data: Record<string, unknown>;
  locale?: string;
}

export interface TemplateRenderResult {
  subject?: string;
  html: string;
  text: string;
}

// ============================================
// Channel-Specific Models
// ============================================

export interface EmailMessage {
  to: string;
  from: string;
  fromName?: string;
  subject: string;
  html: string;
  text?: string;
  replyTo?: string;
  cc?: string[];
  bcc?: string[];
  attachments?: EmailAttachment[];
  headers?: Record<string, string>;
}

export interface EmailAttachment {
  filename: string;
  content: Buffer | string;
  contentType: string;
  disposition?: 'attachment' | 'inline';
}

export interface SMSMessage {
  to: string;
  from: string;
  body: string;
  mediaUrls?: string[];
}

export interface PushMessage {
  token: string;
  title: string;
  body: string;
  data?: Record<string, string>;
  badge?: number;
  sound?: string;
  imageUrl?: string;
  clickAction?: string;
}

export interface InAppMessage {
  userId: string;
  title: string;
  body: string;
  data?: Record<string, unknown>;
  actionUrl?: string;
  imageUrl?: string;
}

// ============================================
// Channel Provider Interfaces
// ============================================

export interface ChannelProvider {
  readonly channel: NotificationChannel;
  readonly name: string;
  
  send(message: any): Promise<ChannelSendResult>;
  sendBatch(messages: any[]): Promise<ChannelSendResult[]>;
  validate(message: any): Promise<ValidationResult>;
  healthCheck(): Promise<ProviderHealth>;
}

export interface ChannelSendResult {
  success: boolean;
  externalId?: string;
  error?: string;
  metadata?: Record<string, unknown>;
}

export interface ValidationResult {
  valid: boolean;
  errors: string[];
}

export interface ProviderHealth {
  healthy: boolean;
  latencyMs: number;
  details?: Record<string, unknown>;
}

// ============================================
// Rate Limiting
// ============================================

export interface RateLimitConfig {
  perUserPerHour: number;
  perUserPerDay: number;
  perChannelPerHour?: Record<NotificationChannel, number>;
}

export interface RateLimitStatus {
  allowed: boolean;
  remaining: number;
  resetAt: Date;
  limit: number;
}

// ============================================
// Retry Policy
// ============================================

export interface RetryPolicy {
  maxAttempts: number;
  baseDelayMs: number;
  maxDelayMs: number;
  exponentialBase: number;
  retryableErrors: string[];
}

export interface RetryContext {
  attempt: number;
  lastError: Error;
  nextRetryAt: Date;
}

// ============================================
// Event Models (for NATS)
// ============================================

export interface NotificationEvent {
  eventId: string;
  eventType: string;
  timestamp: Date;
  payload: Record<string, unknown>;
}

export interface RideEventPayload {
  rideId: string;
  customerId?: string;
  driverId?: string;
  status: string;
  pickupLocation?: { lat: number; lng: number; address: string };
  dropoffLocation?: { lat: number; lng: number; address: string };
  fareAmount?: number;
  currency?: string;
}

export interface PaymentEventPayload {
  paymentId: string;
  rideId: string;
  customerId: string;
  amount: number;
  currency: string;
  status: string;
}

export interface DriverEventPayload {
  driverId: string;
  eventType: 'online' | 'offline' | 'ride_assigned' | 'ride_started' | 'ride_completed';
  rideId?: string;
  location?: { lat: number; lng: number };
}

// ============================================
// Zod Schemas for Validation
// ============================================

export const SendNotificationRequestSchema = z.object({
  userId: z.string().uuid(),
  userType: z.enum(['customer', 'driver']),
  channel: z.nativeEnum(NotificationChannel).optional(),
  templateId: z.string().min(1),
  subject: z.string().optional(),
  data: z.record(z.unknown()),
  priority: z.nativeEnum(NotificationPriority).default(NotificationPriority.NORMAL),
  scheduledAt: z.date().optional(),
  idempotencyKey: z.string().optional(),
});

export const NotificationPreferencesSchema = z.object({
  userId: z.string().uuid(),
  userType: z.enum(['customer', 'driver']),
  email: z.boolean().default(true),
  sms: z.boolean().default(true),
  push: z.boolean().default(true),
  inApp: z.boolean().default(true),
  quietHoursStart: z.string().regex(/^([01]\d|2[0-3]):([0-5]\d)$/).optional(),
  quietHoursEnd: z.string().regex(/^([01]\d|2[0-3]):([0-5]\d)$/).optional(),
  timezone: z.string().default('UTC'),
  categories: z.record(z.boolean()).default({}),
});

export const TemplateSchema = z.object({
  name: z.string().min(1),
  channel: z.nativeEnum(NotificationChannel),
  subject: z.string().optional(),
  content: z.string().min(1),
  engine: z.nativeEnum(TemplateEngine).default(TemplateEngine.HANDLEBARS),
  variables: z.array(z.string()).default([]),
  locale: z.string().default('en'),
});

export const BatchNotificationRequestSchema = z.object({
  notifications: z.array(SendNotificationRequestSchema).min(1).max(1000),
  batchId: z.string().uuid().optional(),
});