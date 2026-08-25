import Fastify, { FastifyInstance } from 'fastify';
import { loadConfig, getConfig } from './config';
import { registerPaymentRoutes } from './handler/payment';
import { PaymentServiceImpl } from './service/payment';
import { ProviderFactory } from './provider';
import { PaymentProviderConfig } from './types';
import pino from 'pino';

async function buildApp(configPath?: string): Promise<FastifyInstance> {
  // Load configuration
  const config = loadConfig(configPath);
  const paymentConfig: PaymentProviderConfig = config.payment as any;

  // Create logger
  const logger = pino({
    level: config.log.level,
    transport: config.log.format === 'console' ? {
      target: 'pino-pretty',
      options: { colorize: true, translateTime: 'HH:MM:ss Z' },
    } : undefined,
  });

  // Create Fastify instance
  const app = Fastify({
    logger: logger,
    ajv: { customOptions: { removeAdditional: 'all' } },
  });

  // Initialize provider
  ProviderFactory.create(paymentConfig);

  // Initialize payment service
  const paymentService = new PaymentServiceImpl(paymentConfig);

  // Register routes
  await registerPaymentRoutes(app, new PaymentServiceImpl(paymentConfig));

  // Health check
  app.get('/health', async () => ({ status: 'healthy', service: 'payment-service' }));
  app.get('/ready', async () => ({ status: 'ready', service: 'payment-service' }));

  // Graceful shutdown
  const gracefulShutdown = async (signal: string) => {
    logger.info({ signal }, 'Shutting down...');
    ProviderFactory.reset();
    await app.close();
    process.exit(0);
  };

  process.on('SIGTERM', () => gracefulShutdown('SIGTERM'));
  process.on('SIGINT', () => gracefulShutdown('SIGINT'));

  return app;
}

async function main() {
  try {
    const configPath = process.env.CONFIG_PATH;
    const app = await buildApp(configPath);
    const config = getConfig();
    
    await app.listen({ 
      port: config.server.port, 
      host: config.server.host 
    });
    
    app.log.info(`Payment service started on ${config.server.host}:${config.server.port}`);
    
    // Start simulator if enabled
    if (config.payment.simulator.enabled) {
      // Simulator endpoints are already registered in routes
      app.log.info(`Simulator enabled on port ${config.server.port}/simulator/*`);
    }
  } catch (err) {
    console.error('Failed to start server:', err);
    process.exit(1);
  }
}

main();