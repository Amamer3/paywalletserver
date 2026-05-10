import type { Request, Response } from 'express';
import { z } from 'zod';
import { asyncHandler } from '../../utils/asyncHandler';
import { initiateDeposit } from './deposit.service';
import { verifyDepositAndCredit } from './depositVerify.service';

const amountSchema = z.string().regex(/^\d+(\.\d{1,2})?$/, 'Invalid amount');

export const initiate = asyncHandler(async (req: Request, res: Response) => {
  if (!req.user) {
    res.status(401).json({ error: 'Unauthorized' });
    return;
  }
  const body = z.object({ amountGHS: amountSchema }).parse(req.body);
  const data = await initiateDeposit(req.user.id, body.amountGHS);
  res.status(200).json(data);
});

const verifyBody = z.object({
  reference: z.string().min(1).max(256),
});

/** Confirms payment with Paystack’s verify API and credits the wallet (covers missed webhooks, e.g. localhost). */
export const verify = asyncHandler(async (req: Request, res: Response) => {
  if (!req.user) {
    res.status(401).json({ error: 'Unauthorized' });
    return;
  }
  const body = verifyBody.parse(req.body);
  const data = await verifyDepositAndCredit({
    userId: req.user.id,
    reference: body.reference,
  });
  res.status(200).json(data);
});
