import { Router } from 'express';
import { authenticate } from '../../middleware/auth';
import { requireAdmin } from '../../middleware/requireAdmin';
import * as c from './admin.controller';

const r = Router();

r.use(authenticate, requireAdmin);

r.get('/dashboard', c.dashboard);
r.get('/users', c.users);
r.get('/reconciliation', c.reconciliation);
r.post('/reconciliation/run', c.reconciliationRun);
r.get('/transfers/pending', c.transfersPending);
r.post('/transfers/:id/resolve', c.resolveTransfer);
r.post('/users/:id/suspend', c.suspend);

export const adminRoutes = r;
