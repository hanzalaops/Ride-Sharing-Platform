import * as fs from 'fs';
import * as path from 'path';
import * as yaml from 'js-yaml';
import { z } from 'zod';

const ConfigSchema = z.object({
  server: z.object({
    host: z.string().default('0.0.0.0'),
    port: z.number().default(8085),
    grpcPort: z.number().default(9095),
    readTimeout: z.string().default('10s'),
    writeTimeout: z.string().default('10s'),
    idleTimeout: z.string().default('60s'),
  }),
  database: z.object({
    host: z.string().default('localhost'),
    port: z.number().default(5432),
    user: z.string().default('postgres'),
    password: z.string().default('postgres'),
    dbname: z.string().default('payment_service'),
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
  payment: z.object({
    provider: z.enum(['mock', 'stripe', 'sandbox']).default('mock'),
    defaultCurrency: z.string().default('USD'),
    platformFeePercent: z.number().default(20.0),
    minAmount: z.number().default(100),
    maxAmount: z.number().default(1000000),
    refundWindowDays: z.number().default(30),
    webhookTimeoutSec: z.number().default(10),
    webhookMaxRetries: z.number().default(5),
    mock: z.object({
      successRate: z.number().min(0).max(1).default(0.95),
      latencyMs: z.number().default(100),
      failureModes: z.array(z.string()).default([
        'insufficient_funds',
        'card_declined',
        'network_error',
        'expired_card',
        'fraud_suspected',
      ]),
    }),
    stripe: z.object({
      apiKey: z.string().optional(),
      webhookSecret: z.string().optional(),
      testMode: z.boolean().default(true),
    }),
    simulator: z.object({
      enabled: z.boolean().default(true),
      port: z.number().default(8086),
      uiEnabled: z.boolean().default(true),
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