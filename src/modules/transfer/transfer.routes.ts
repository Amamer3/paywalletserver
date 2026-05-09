import { Router } from 'express';
import { authenticate } from '../../middleware/auth';
import { require2FA } from '../../middleware/require2FA';
import { transferUserLimiter } from '../../middleware/rateLimiter';
import * as c from './transfer.controller';

const r = Router();

r.use(authenticate, require2FA, transferUserLimiter());
r.post('/initiate', c.initiate);
r.get('/history', c.history);
r.get('/:id', c.one);

export const transferRoutes = r;
