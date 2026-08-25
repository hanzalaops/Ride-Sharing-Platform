import * as fs from 'fs';
import * as path from 'path';
import * as yaml from 'js-yaml';
import { z } from 'zod';

const ConfigSchema = z.object({
  server: z.object({
    host: z.string().default('0.0.0.0'),
    port: z.number().default(8086),
    grpcPort: z.number().default(9096),
    readTimeout: z.string().default('10s'),
    writeTimeout: z.string().default('10s'),
    idleTimeout: z.string().default('60s'),
  }),
  database: z.object({
    host: z.string().default('localhost'),
    port: z.number().default(5432),
    user: z.string().default('postgres'),
    password: z.string().default('postgres'),
    dbname: z.string().default('notification_service'),
    sslMode: z.string().default('disable'),
    maxConnections: z.number().default(25),
    minConnections: z.number().default(5),
  }),
  redis: z.object({
    host: z.string().default('localhost'),
    port: z.number().default(6379),
    password: z.string().default(''),
    db: z.number().default(0),
    poolSize: z.number().default(10),
  }),
  nats: z.object({
    url: z.string().default('nats://localhost:4222'),
    maxReconnect: z.number().default(10),
    reconnectWait: z.string().default('5s'),
    jetstreamDomain: z.string().default('rideshare'),
  }),
  auth: z.object({
    jwtSecret: z.string().default('dev-secret'),
    authService: z.string().default('localhost:9090'),
  }),
  notification: z.object({
    defaultChannel: z.enum(['email', 'sms', 'push', 'in_app']).default('email'),
    retry: z.object({
      maxAttempts: z.number().default(5),
      baseDelayMs: z.number().default(1000),
      maxDelayMs: z.number().default(300000),
      exponentialBase: z.number().default(2),
    }),
    batch: z.object({
      enabled: z.boolean().default(true),
      maxBatchSize: z.number().default(100),
      flushIntervalMs: z.number().default(5000),
    }),
    rateLimit: z.object({
      perUserPerHour: z.number().default(100),
      perUserPerDay: z.number().default(500),
    }),
    templates: z.object({
      directory: z.string().default('./templates'),
      autoReload: z.boolean().default(true),
    }),
    email: z.object({
      enabled: z.boolean().default(true),
      provider: z.enum(['sendgrid', 'smtp', 'mock']).default('mock'),
      sendgrid: z.object({
        apiKey: z.string().optional(),
        fromEmail: z.string().default('noreply@rideshare.com'),
        fromName: z.string().default('RideShare'),
      }),
      smtp: z.object({
        host: z.string().default('smtp.gmail.com'),
        port: z.number().default(587),
        secure: z.boolean().default(false),
        user: z.string().optional(),
        pass: z.string().optional(),
        fromEmail: z.string().default('noreply@rideshare.com'),
        fromName: z.string().default('RideShare'),
      }),
    }),
    sms: z.object({
      enabled: z.boolean().default(true),
      provider: z.enum(['twilio', 'mock']).default('mock'),
      twilio: z.object({
        accountSid: z.string().optional(),
        authToken: z.string().optional(),
        fromNumber: z.string().optional(),
        messagingServiceSid: z.string().optional(),
      }),
    }),
    push: z.object({
      enabled: z.boolean().default(true),
      provider: z.enum(['firebase', 'apns', 'mock']).default('mock'),
      firebase: z.object({
        projectId: z.string().optional(),
        privateKey: z.string().optional(),
        clientEmail: z.string().optional(),
      }),
      apns: z.object({
        keyId: z.string().optional(),
        teamId: z.string().optional(),
        bundleId: z.string().optional(),
        privateKey: z.string().optional(),
        production: z.boolean().default(false),
      }),
    }),
  }),
  log: z.object({
    level: z.enum(['trace', 'debug', 'info', 'warn', 'error']).default('info'),
    format: z.enum(['json', 'console']).default('console'),
  }),
});

export type Config = z.infer<typeof ConfigSchema>;

let cachedConfig: Config | null = null;

export function loadConfig(configPath?: string): Config {
  if (cachedConfig) return cachedConfig;

  const filePath = configPath || path.resolve(process.cwd(), 'config.yaml');
  
  if (!fs.existsSync(filePath)) {
    throw new Error(`Config file not found: ${filePath}`);
  }

  const fileContent = fs.readFileSync(filePath, 'utf-8');
  const parsed = yaml.load(fileContent);
  
  // Replace environment variables
  const configStr = JSON.stringify(parsed);
  const replacedStr = configStr.replace(/\$\{([^}]+)\}/g, (_, key) => {
    return process.env[key] || '';
  });
  const replaced = JSON.parse(replacedStr);

  const result = ConfigSchema.parse(replaced);
  cachedConfig = result;
  return result;
}

export function getConfig(): Config {
  if (!cachedConfig) {
    return loadConfig();
  }
  return cachedConfig;
}