import type { Request, Response } from 'express';
import { z } from 'zod';
import { asyncHandler } from '../../utils/asyncHandler';
import { getTransfer, initiateTransfer, listTransfers } from './transfer.service';

const amountSchema = z.string().regex(/^\d+(\.\d{1,2})?$/, 'Invalid amount');

const initiateBody = z.object({
  amountGHS: amountSchema,
  momoNumber: z.string().regex(/^0[0-9]{9}$/, 'MoMo number must be 10 digits starting with 0'),
  momoNetwork: z.enum(['MTN', 'TELECEL', 'AIRTELTIGO']),
});

export const initiate = asyncHandler(async (req: Request, res: Response) => {
  if (!req.user) {
    res.status(401).json({ error: 'Unauthorized' });
    return;
  }
  const body = initiateBody.parse(req.body);
  const result = await initiateTransfer({
    userId: req.user.id,
    amountGHS: body.amountGHS,
    momoNumber: body.momoNumber,
    momoNetwork: body.momoNetwork,
  });
  res.status(202).json({ message: 'Transfer initiated.', ...result });
});

export const history = asyncHandler(async (req: Request, res: Response) => {
  if (!req.user) {
    res.status(401).json({ error: 'Unauthorized' });
    return;
  }
  const q = z
    .object({
      page: z.coerce.number().int().min(1).default(1),
      pageSize: z.coerce.number().int().min(1).max(100).default(20),
    })
    .parse(req.query);
  const data = await listTransfers(req.user.id, q.page, q.pageSize);
  res.json(data);
});

export const one = asyncHandler(async (req: Request, res: Response) => {
  if (!req.user) {
    res.status(401).json({ error: 'Unauthorized' });
    return;
  }
  const p = z.object({ id: z.string().uuid() }).parse(req.params);
  const t = await getTransfer(req.user.id, p.id);
  res.json(t);
});
