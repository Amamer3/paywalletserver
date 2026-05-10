import { Router } from 'express';
import { authenticate } from '../../middleware/auth';
import { require2FA } from '../../middleware/require2FA';
import { depositUserLimiter } from '../../middleware/rateLimiter';
import * as c from './deposit.controller';

const r = Router();

r.use(authenticate, require2FA, depositUserLimiter());
r.post('/initiate', c.initiate);
r.post('/verify', c.verify);

export const depositRoutes = r;
