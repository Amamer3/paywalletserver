import { Router } from 'express';
import { authenticate } from '../../middleware/auth';
import { require2FA } from '../../middleware/require2FA';
import {
  authIpLimiter,
  verify2FAIpLimiter,
} from '../../middleware/rateLimiter';
import * as c from './auth.controller';

const r = Router();

r.post('/register', authIpLimiter, c.register);
r.post('/bootstrap-admin', authIpLimiter, c.bootstrapAdminHandler);
r.post('/login', authIpLimiter, c.login);
r.post('/verify-2fa', verify2FAIpLimiter, c.verify2FA);
r.post('/refresh', c.refresh);
r.post('/logout', authenticate, c.logout);

r.post('/setup-2fa', authenticate, c.setup2fa);
r.post('/confirm-2fa', authenticate, c.confirm2fa);
r.post('/disable-2fa', authenticate, require2FA, c.disable2fa);

export const authRoutes = r;
