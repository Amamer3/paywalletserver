import cors from 'cors';
import express from 'express';
import helmet from 'helmet';
import { corsAllowedOrigins } from './config/env';
import { authRoutes } from './modules/auth/auth.routes';
import { walletRoutes } from './modules/wallet/wallet.routes';
import { depositRoutes } from './modules/deposit/deposit.routes';
import { transferRoutes } from './modules/transfer/transfer.routes';
import { webhookRoutes } from './modules/webhook/webhook.routes';
import { adminRoutes } from './modules/admin/admin.routes';
import { docsRouter } from './modules/docs/docs.routes';
import { errorHandler, notFoundHandler } from './middleware/errorHandler';
import { generalApiLimiter } from './middleware/rateLimiter';

export function createApp(): express.Application {
  const app = express();

  app.use(
    cors({
      origin: corsAllowedOrigins(),
      credentials: true,
    })
  );

  const strictHelmet = helmet({
    crossOriginResourcePolicy: { policy: 'cross-origin' },
  });
  const docsHelmet = helmet({ contentSecurityPolicy: false });
  app.use((req, res, next) => {
    const p = req.path ?? '';
    if (p.startsWith('/api/scalar')) {
      docsHelmet(req, res, next);
      return;
    }
    strictHelmet(req, res, next);
  });

  app.use(
    '/api/webhook/paystack',
    express.raw({ type: 'application/json' }),
    webhookRoutes
  );

  app.use(express.json({ limit: '1mb' }));

  app.use('/api/scalar', docsRouter);

  app.use('/api', generalApiLimiter);

  app.use('/api/auth', authRoutes);
  app.use('/api/wallet', walletRoutes);
  app.use('/api/deposit', depositRoutes);
  app.use('/api/transfer', transferRoutes);
  app.use('/api/admin', adminRoutes);

  app.use(notFoundHandler);
  app.use(errorHandler);

  return app;
}
