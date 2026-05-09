import { config as loadEnv } from 'dotenv';
import { z } from 'zod';

loadEnv();

if (process.env.NODE_ENV === 'test') {
  process.env.DATABASE_URL ??=
    'postgresql://user:pass@localhost:5432/paywallet_test';
  process.env.JWT_ACCESS_SECRET ??= 'test_access_secret_minimum_32_chars__';
  process.env.JWT_REFRESH_SECRET ??= 'test_refresh_secret_minimum_32_chars_';
  process.env.JWT_PRE_AUTH_SECRET ??= 'test_pre_auth_secret_minimum_32_chars';
  process.env.PAYSTACK_SECRET_KEY ??= 'sk_test_placeholder_min_length_xx';
  process.env.PAYSTACK_PUBLIC_KEY ??= 'pk_test_placeholder_min_length_xx';
  process.env.PAYSTACK_WEBHOOK_SECRET ??= 'webhook_placeholder_minimum_length_ok';
  process.env.TOTP_ENCRYPTION_KEY ??=
    '0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef';
}

const envSchema = z.object({
  NODE_ENV: z.enum(['development', 'production', 'test']).default('development'),
  PORT: z.coerce.number().default(5000),
  DATABASE_URL: z.string().min(1),

  JWT_ACCESS_SECRET: z.string().min(32),
  JWT_REFRESH_SECRET: z.string().min(32),
  JWT_PRE_AUTH_SECRET: z.string().min(32),
  JWT_ACCESS_EXPIRES: z.string().default('15m'),
  JWT_REFRESH_EXPIRES: z.string().default('7d'),
  JWT_PRE_AUTH_EXPIRES: z.string().default('5m'),

  PAYSTACK_SECRET_KEY: z.string().min(1),
  PAYSTACK_PUBLIC_KEY: z.string().min(1),
  PAYSTACK_WEBHOOK_SECRET: z.string().min(1),

  TOTP_ENCRYPTION_KEY: z.string().regex(/^[0-9a-fA-F]{64}$/, 'TOTP_ENCRYPTION_KEY must be 64 hex chars (32 bytes)'),

  ADMIN_EMAIL: z.string().email().optional(),

  /** Comma-separated browser origins allowed for CORS. In development, common localhost URLs are used if unset. */
  CORS_ORIGINS: z.preprocess(
    (v) => (v === '' || v === undefined ? undefined : v),
    z.string().optional()
  ),

  /** When set (≥32 chars), enables POST /api/auth/bootstrap-admin until an ADMIN user exists. */
  BOOTSTRAP_ADMIN_SECRET: z.preprocess(
    (v) => (v === '' || v === undefined ? undefined : v),
    z.string().min(32).optional()
  ),

  RESEND_API_KEY: z.string().optional(),
  SMTP_HOST: z.string().optional(),
  SMTP_PORT: z.coerce.number().optional(),
  SMTP_USER: z.string().optional(),
  SMTP_PASS: z.string().optional(),
  EMAIL_FROM: z.string().optional(),
});

export type Env = z.infer<typeof envSchema>;

function parseEnv(): Env {
  const parsed = envSchema.safeParse(process.env);
  if (!parsed.success) {
    const msg = parsed.error.flatten().fieldErrors;
    throw new Error(`Invalid environment: ${JSON.stringify(msg)}`);
  }
  return parsed.data;
}

export const env = parseEnv();

const DEV_CORS_DEFAULTS = [
  'http://localhost:8080',
  'http://127.0.0.1:8080',
  'http://localhost:5173',
  'http://localhost:3000',
] as const;

/** Origins allowed by `cors`; `false` means cross-origin browser requests are disabled until `CORS_ORIGINS` is set. */
export function corsAllowedOrigins(): string[] | false {
  const raw = env.CORS_ORIGINS;
  if (raw) {
    const list = raw.split(',').map((s) => s.trim()).filter(Boolean);
    return list.length ? list : false;
  }
  if (env.NODE_ENV === 'development') {
    return [...DEV_CORS_DEFAULTS];
  }
  return false;
}
