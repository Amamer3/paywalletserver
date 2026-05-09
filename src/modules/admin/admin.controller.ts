import type { Request, Response } from 'express';
import { z } from 'zod';
import { asyncHandler } from '../../utils/asyncHandler';
import {
  getDashboard,
  listPendingTransfers,
  listReconciliationLogs,
  listUsers,
  resolveTransferById,
  suspendUser,
  triggerReconciliation,
} from './admin.service';

export const dashboard = asyncHandler(async (_req: Request, res: Response) => {
  const data = await getDashboard();
  res.json(data);
});

export const users = asyncHandler(async (req: Request, res: Response) => {
  const q = z
    .object({
      page: z.coerce.number().int().min(1).default(1),
      pageSize: z.coerce.number().int().min(1).max(200).default(50),
    })
    .parse(req.query);
  const data = await listUsers(q.page, q.pageSize);
  res.json(data);
});

export const reconciliation = asyncHandler(async (req: Request, res: Response) => {
  const q = z
    .object({
      page: z.coerce.number().int().min(1).default(1),
      pageSize: z.coerce.number().int().min(1).max(100).default(30),
    })
    .parse(req.query);
  const data = await listReconciliationLogs(q.page, q.pageSize);
  res.json(data);
});

export const reconciliationRun = asyncHandler(async (_req: Request, res: Response) => {
  await triggerReconciliation();
  res.status(204).send();
});

export const transfersPending = asyncHandler(async (_req: Request, res: Response) => {
  const items = await listPendingTransfers();
  res.json({ items });
});

export const resolveTransfer = asyncHandler(async (req: Request, res: Response) => {
  const p = z.object({ id: z.string().uuid() }).parse(req.params);
  await resolveTransferById(p.id);
  res.status(204).send();
});

export const suspend = asyncHandler(async (req: Request, res: Response) => {
  const p = z.object({ id: z.string().uuid() }).parse(req.params);
  await suspendUser(p.id);
  res.status(204).send();
});
