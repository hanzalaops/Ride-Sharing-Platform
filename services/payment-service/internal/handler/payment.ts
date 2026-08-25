import { FastifyInstance, FastifyRequest, FastifyReply } from 'fastify';
import { PaymentService } from '../service/payment';
import { 
  ChargeRequest, 
  RefundRequest, 
  TopUpRequest, 
  CreatePayoutRequest,
  CustomerRequest,
  PaymentProviderConfig,
  ChargeResult,
  RefundResult,
  Payment,
  Wallet,
  WalletTransaction,
  Payout,
  Customer,
  MockProvider,
} from '../types';
import { z } from 'zod';
import { generateIdempotencyKey } from '../types';

// Validation schemas
const chargeRequestSchema = z.object({
  rideId: z.string().uuid(),
  customerId: z.string().uuid(),
  driverId: z.string().uuid().optional(),
  amount: z.number().int().positive(),
  currency: z.string().length(3).default('USD'),
  paymentMethodId: z.string().optional(),
  paymentMethodType: z.enum(['card', 'wallet', 'cash', 'bank_transfer']),
  idempotencyKey: z.string().optional(),
  description: z.string().min(1),
  metadata: z.record(z.string()).optional(),
});

const refundRequestSchema = z.object({
  paymentId: z.string().uuid(),
  amount: z.number().int().positive().optional(),
  reason: z.string().min(1),
  idempotencyKey: z.string().optional(),
});

const topUpRequestSchema = z.object({
  customerId: z.string().uuid(),
  amount: z.number().int().positive(),
  currency: z.string().length(3).default('USD'),
  paymentMethodId: z.string().uuid(),
  idempotencyKey: z.string().optional(),
});

const createPayoutRequestSchema = z.object({
  driverId: z.string().uuid(),
  periodStart: z.string().datetime(),
  periodEnd: z.string().datetime(),
  rideIds: z.array(z.string().uuid()),
});

const customerRequestSchema = z.object({
  email: z.string().email(),
  name: z.string().optional(),
  phone: z.string().optional(),
  metadata: z.record(z.string()).optional(),
});

export async function registerPaymentRoutes(
  app: FastifyInstance,
  paymentService: PaymentService
) {
  // ============================================
  // Core Payment Endpoints
  // ============================================

  app.post<{ Body: ChargeRequest }>('/payments', {
    schema: {
      body: chargeRequestSchema,
      response: {
        201: { $ref: 'ChargeResult#' },
        400: { $ref: 'ErrorResponse#' },
        409: { $ref: 'ErrorResponse#' },
      },
    },
  }, async (request: FastifyRequest<{ Body: ChargeRequest }>, reply: FastifyReply) => {
    const body = request.body;
    const idempotencyKey = body.idempotencyKey || generateIdempotencyKey();
    
    try {
      const result = await paymentService.processPayment({
        ...body,
        idempotencyKey,
      });
      return reply.code(201).send(result);
    } catch (error: any) {
      if (error.message.includes('already') || error.message.includes('idempotency')) {
        return reply.code(409).send({ error: error.message });
      }
      return reply.code(400).send({ error: error.message });
    }
  });

  app.post<{ Body: RefundRequest }>('/payments/:paymentId/refund', {
    schema: {
      params: z.object({ paymentId: z.string().uuid() }),
      body: refundRequestSchema,
      response: {
        200: { $ref: 'RefundResult#' },
        400: { $ref: 'ErrorResponse#' },
        404: { $ref: 'ErrorResponse#' },
      },
    },
  }, async (request: FastifyRequest<{ Params: { paymentId: string }; Body: RefundRequest }>, reply: FastifyReply) => {
    try {
      const result = await paymentService.refundPayment({
        ...request.body,
        paymentId: request.params.paymentId,
        idempotencyKey: request.body.idempotencyKey || generateIdempotencyKey(),
      });
      return reply.send(result);
    } catch (error: any) {
      if (error.message.includes('not found')) {
        return reply.code(404).send({ error: error.message });
      }
      return reply.code(400).send({ error: error.message });
    }
  });

  app.get<{ Params: { paymentId: string } }>('/payments/:paymentId', {
    schema: {
      params: z.object({ paymentId: z.string().uuid() }),
      response: {
        200: { $ref: 'Payment#' },
        404: { $ref: 'ErrorResponse#' },
      },
    },
  }, async (request: FastifyRequest<{ Params: { paymentId: string } }>, reply: FastifyReply) => {
    const payment = await paymentService.getPayment(request.params.paymentId);
    if (!payment) {
      return reply.code(404).send({ error: 'Payment not found' });
    }
    return reply.send(payment);
  });

  app.get<{ Querystring: { rideId?: string; customerId?: string } }>('/payments', {
    schema: {
      querystring: z.object({
        rideId: z.string().uuid().optional(),
        customerId: z.string().uuid().optional(),
      }),
      response: {
        200: z.array(z.any()),
      },
    },
  }, async (request: FastifyRequest<{ Querystring: { rideId?: string; customerId?: string } }>, reply: FastifyReply) => {
    const { rideId, customerId } = request.query;
    let payments;
    if (rideId) {
      payments = await paymentService.getPaymentsByRide(rideId);
    } else if (customerId) {
      payments = await paymentService.getPaymentsByCustomer(customerId);
    } else {
      return reply.code(400).send({ error: 'rideId or customerId required' });
    }
    return reply.send(payments);
  });

  // ============================================
  // Wallet Endpoints
  // ============================================

  app.get<{ Params: { customerId: string } }>('/wallets/:customerId', {
    schema: {
      params: z.object({ customerId: z.string().uuid() }),
      response: {
        200: { $ref: 'Wallet#' },
        404: { $ref: 'ErrorResponse#' },
      },
    },
  }, async (request: FastifyRequest<{ Params: { customerId: string } }>, reply: FastifyReply) => {
    const wallet = await paymentService.getWallet(request.params.customerId);
    if (!wallet) {
      return reply.code(404).send({ error: 'Wallet not found' });
    }
    return reply.send(wallet);
  });

  app.post<{ Body: TopUpRequest }>('/wallets/topup', {
    schema: {
      body: topUpRequestSchema,
      response: {
        201: { $ref: 'WalletTransaction#' },
        400: { $ref: 'ErrorResponse#' },
      },
    },
  }, async (request: FastifyRequest<{ Body: TopUpRequest }>, reply: FastifyReply) => {
    const idempotencyKey = request.body.idempotencyKey || generateIdempotencyKey();
    try {
      const transaction = await paymentService.topUpWallet({
        ...request.body,
        idempotencyKey,
      });
      return reply.code(201).send(transaction);
    } catch (error: any) {
      return reply.code(400).send({ error: error.message });
    }
  });

  app.get<{ Params: { customerId: string } }>('/wallets/:customerId/transactions', {
    schema: {
      params: z.object({ customerId: z.string().uuid() }),
      querystring: z.object({ limit: z.number().int().positive().max(100).default(50) }),
      response: {
        200: z.array(z.any()),
      },
    },
  }, async (request: FastifyRequest<{ Params: { customerId: string }; Querystring: { limit?: number } }>, reply: FastifyReply) => {
    const transactions = await paymentService.getWalletTransactions(request.params.customerId, request.query.limit);
    return reply.send(transactions);
  });

  // ============================================
  // Payout Endpoints
  // ============================================

  app.post<{ Body: CreatePayoutRequest }>('/payouts', {
    schema: {
      body: createPayoutRequestSchema,
      response: {
        201: { $ref: 'Payout#' },
        400: { $ref: 'ErrorResponse#' },
      },
    },
  }, async (request: FastifyRequest<{ Body: CreatePayoutRequest }>, reply: FastifyReply) => {
    try {
      const payout = await paymentService.createPayout(request.body);
      return reply.code(201).send(payout);
    } catch (error: any) {
      return reply.code(400).send({ error: error.message });
    }
  });

  app.get<{ Params: { payoutId: string } }>('/payouts/:payoutId', {
    schema: {
      params: z.object({ payoutId: z.string().uuid() }),
      response: {
        200: { $ref: 'Payout#' },
        404: { $ref: 'ErrorResponse#' },
      },
    },
  }, async (request: FastifyRequest<{ Params: { payoutId: string } }>, reply: FastifyReply) => {
    const payout = await paymentService.getPayout(request.params.payoutId);
    if (!payout) {
      return reply.code(404).send({ error: 'Payout not found' });
    }
    return reply.send(payout);
  });

  app.get<{ Params: { driverId: string } }>('/drivers/:driverId/payouts', {
    schema: {
      params: z.object({ driverId: z.string().uuid() }),
      response: {
        200: z.array(z.any()),
      },
    },
  }, async (request: FastifyRequest<{ Params: { driverId: string } }>, reply: FastifyReply) => {
    const payouts = await paymentService.getPayoutsByDriver(request.params.driverId);
    return reply.send(payouts);
  });

  // ============================================
  // Customer Endpoints
  // ============================================

  app.post<{ Body: CustomerRequest }>('/customers', {
    schema: {
      body: customerRequestSchema,
      response: {
        201: { $ref: 'Customer#' },
        400: { $ref: 'ErrorResponse#' },
      },
    },
  }, async (request: FastifyRequest<{ Body: CustomerRequest }>, reply: FastifyReply) => {
    const customer = await paymentService.createCustomer(request.body);
    return reply.code(201).send(customer);
  });

  app.get<{ Params: { customerId: string } }>('/customers/:customerId', {
    schema: {
      params: z.object({ customerId: z.string().uuid() }),
      response: {
        200: { $ref: 'Customer#' },
        404: { $ref: 'ErrorResponse#' },
      },
    },
  }, async (request: FastifyRequest<{ Params: { customerId: string } }>, reply: FastifyReply) => {
    const customer = await paymentService.getCustomer(request.params.customerId);
    if (!customer) {
      return reply.code(404).send({ error: 'Customer not found' });
    }
    return reply.send(customer);
  });

  // ============================================
  // Webhook Endpoint
  // ============================================

  app.post('/webhooks', {
    schema: {
      body: { type: 'object' },
      response: {
        200: z.object({ received: z.boolean() }),
      },
    },
  }, async (request: FastifyRequest, reply: FastifyReply) => {
    const signature = request.headers['stripe-signature'] as string || '';
    await paymentService.handleWebhook(Buffer.from(JSON.stringify(request.body)), signature);
    return reply.send({ received: true });
  });

  // ============================================
  // Provider Admin Endpoints
  // ============================================

  app.get('/provider/health', async (_request: FastifyRequest, reply: FastifyReply) => {
    const health = await paymentService.getProviderHealth();
    return reply.send(health);
  });

  app.get('/provider/info', async (_request: FastifyRequest, reply: FastifyReply) => {
    const provider = paymentService.getProvider();
    return reply.send({
      name: provider.name,
      health: await provider.healthCheck(),
    });
  });

  // ============================================
  // Simulator Endpoints (Mock Provider Only)
  // ============================================

  app.get('/simulator/state', async (_request: FastifyRequest, reply: FastifyReply) => {
    const provider = paymentService.getProvider();
    if (provider.name !== 'mock') {
      return reply.code(400).send({ error: 'Simulator only available with mock provider' });
    }

    const mockProvider = provider as unknown as { 
      getAllPayments: () => any[];
      getAllRefunds: () => any[];
      getAllCustomers: () => any[];
      getAllWallets: () => any[];
      getConfig: () => any;
      isFailureActive: () => boolean;
      getFailureMode: () => any;
    };

    return reply.send({
      payments: mockProvider.getAllPayments().length,
      refunds: mockProvider.getAllRefunds().length,
      customers: mockProvider.getAllCustomers().length,
      wallets: mockProvider.getAllWallets().length,
      config: mockProvider.getConfig(),
      failureInjection: {
        active: mockProvider.isFailureActive(),
        mode: mockProvider.getFailureMode(),
      },
    });
  });

  app.get('/simulator/payments', async (_request: FastifyRequest, reply: FastifyReply) => {
    const provider = paymentService.getProvider();
    if (provider.name !== 'mock') {
      return reply.code(400).send({ error: 'Simulator only available with mock provider' });
    }

    const mockProvider = provider as unknown as { getAllPayments: () => any[] };
    return reply.send(mockProvider.getAllPayments());
  });

  app.get('/simulator/refunds', async (_request: FastifyRequest, reply: FastifyReply) => {
    const provider = paymentService.getProvider();
    if (provider.name !== 'mock') {
      return reply.code(400).send({ error: 'Simulator only available with mock provider' });
    }

    const mockProvider = provider as unknown as { getAllRefunds: () => any[] };
    return reply.send(mockProvider.getAllRefunds());
  });

  app.get('/simulator/customers', async (_request: FastifyRequest, reply: FastifyReply) => {
    const provider = paymentService.getProvider();
    if (provider.name !== 'mock') {
      return reply.code(400).send({ error: 'Simulator only available with mock provider' });
    }

    const mockProvider = provider as unknown as { getAllCustomers: () => any[] };
    return reply.send(mockProvider.getAllCustomers());
  });

  app.get('/simulator/wallets', async (_request: FastifyRequest, reply: FastifyReply) => {
    const provider = paymentService.getProvider();
    if (provider.name !== 'mock') {
      return reply.code(400).send({ error: 'Simulator only available with mock provider' });
    }

    const mockProvider = provider as unknown as { getAllWallets: () => any[] };
    return reply.send(mockProvider.getAllWallets());
  });

  app.post('/simulator/failure', {
    schema: {
      body: z.object({
        mode: z.enum(['insufficient_funds', 'card_declined', 'network_error', 'expired_card', 'fraud_suspected']).optional(),
        active: z.boolean().default(true),
      }),
    },
  }, async (request: FastifyRequest<{ Body: { mode?: string; active: boolean } }>, reply: FastifyReply) => {
    const provider = paymentService.getProvider();
    if (provider.name !== 'mock') {
      return reply.code(400).send({ error: 'Simulator only available with mock provider' });
    }

    const mockProvider = provider as unknown as { 
      setFailureMode: (mode?: string) => void;
      getConfig: () => any;
    };

    mockProvider.setFailureMode(request.body.active ? request.body.mode : undefined);
    return reply.send({ success: true, config: mockProvider.getConfig() });
  });

  app.post('/simulator/config', {
    schema: {
      body: z.object({
        successRate: z.number().min(0).max(1).optional(),
        latencyMs: z.number().int().positive().optional(),
        failureModes: z.array(z.string()).optional(),
      }),
    },
  }, async (request: FastifyRequest<{ Body: any }>, reply: FastifyReply) => {
    const provider = paymentService.getProvider();
    if (provider.name !== 'mock') {
      return reply.code(400).send({ error: 'Simulator only available with mock provider' });
    }

    const mockProvider = provider as unknown as { updateConfig: (config: any) => void; getConfig: () => any };
    mockProvider.updateConfig(request.body);
    return reply.send({ success: true, config: mockProvider.getConfig() });
  });

  app.post('/simulator/reset', async (_request: FastifyRequest, reply: FastifyReply) => {
    const provider = paymentService.getProvider();
    if (provider.name !== 'mock') {
      return reply.code(400).send({ error: 'Simulator only available with mock provider' });
    }

    const mockProvider = provider as unknown as { reset: () => void };
    mockProvider.reset();
    return reply.send({ success: true, message: 'Simulator state reset' });
  });

  // Charge simulation endpoint
  app.post('/simulator/charge', {
    schema: {
      body: z.object({
        rideId: z.string().uuid(),
        customerId: z.string().uuid(),
        amount: z.number().int().positive(),
        currency: z.string().length(3).default('USD'),
        paymentMethodType: z.enum(['card', 'wallet']).default('card'),
      }),
    },
  }, async (request: FastifyRequest<{ Body: any }>, reply: FastifyReply) => {
    const provider = paymentService.getProvider();
    if (provider.name !== 'mock') {
      return reply.code(400).send({ error: 'Simulator only available with mock provider' });
    }

    // Use the service directly
    const idempotencyKey = generateIdempotencyKey();
    const result = await (provider as any).service?.processPayment?.({
      ...request.body,
      idempotencyKey,
    }) || await (provider as any).charge?.({
      ...request.body,
      idempotencyKey,
    });

    return reply.send({ success: true, result });
  });
}