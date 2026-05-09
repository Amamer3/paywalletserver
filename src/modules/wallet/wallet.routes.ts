import { Router } from 'express';
import { authenticate } from '../../middleware/auth';
import { require2FA } from '../../middleware/require2FA';
import * as c from './wallet.controller';

const r = Router();

r.use(authenticate, require2FA);
r.get('/balance', c.balance);
r.get('/transactions', c.transactions);

export const walletRoutes = r;
