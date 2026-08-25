import Fastify, { FastifyInstance } from 'fastify';
import { loadConfig, getConfig } from './config';
import { registerNotificationRoutes } from './handler/notification';
import { NotificationServiceImpl } from './service/notification';
import { ChannelFactory } from './channel/factory';
import { TemplateService } from './template/engine';
import pino from 'pino';
import Redis from 'ioredis';

async function buildApp(configPath?: string): Promise<FastifyInstance> {
  // Load configuration
  const config = loadConfig(configPath);

  // Create logger
  const logger = pino({
    level: config.log.level,
    transport: config.log.format === 'console' ? {
      target: 'pino-pretty',
      options: { colorize: true, translateTime: 'HH:MM:ss Z' },
    } : undefined,
  });

  // Create Redis client
  const redis = new Redis({
    host: config.redis.host,
    port: config.redis.port,
    password: config.redis.password || undefined,
    db: config.redis.db,
    maxRetriesPerRequest: 3,
    retryStrategy: (times) => Math.min(times * 100, 3000),
    lazyConnect: true,
  });

  redis.on('error', (err) => logger.error({ err }, 'Redis error'));
  redis.on('connect', () => logger.info('Redis connected'));

  await redis.connect();

  // Create Fastify instance
  const app = Fastify({
    logger: logger,
    ajv: { customOptions: { removeAdditional: 'all' } },
  });

  // Initialize services
  const templateService = new TemplateService(
    config.notification.templates.directory,
    config.notification.templates.auto_reload
  );

  const channelFactory = new ChannelFactory(config);

  const notificationService = new NotificationServiceImpl(config, redis);

  // Register routes
  await registerNotificationRoutes(app, notificationService);

  // Health check
  app.get('/health', async () => ({ status: 'healthy', service: 'notification-service' }));
  app.get('/ready', async () => ({ status: 'ready', service: 'notification-service' }));

  // Graceful shutdown
  const gracefulShutdown = async (signal: string) => {
    logger.info({ signal }, 'Shutting down...');
    await redis.quit();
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
    
    app.log.info(`Notification service started on ${config.server.host}:${config.server.port}`);
  } catch (err) {
    console.error('Failed to start server:', err);
    process.exit(1);
  }
}

main();