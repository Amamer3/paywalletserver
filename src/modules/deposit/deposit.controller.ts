import type { Request, Response } from 'express';
import { z } from 'zod';
import { asyncHandler } from '../../utils/asyncHandler';
import { initiateDeposit } from './deposit.service';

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
