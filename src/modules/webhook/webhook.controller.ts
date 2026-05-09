import crypto from 'node:crypto';
import type { Prisma } from '@prisma/client';
import type { NextFunction, Request, Response } from 'express';
import { prisma } from '../../config/db';
import { env } from '../../config/env';
import { notifyUser } from '../../utils/notify';
import { isPrismaUniqueViolation } from '../../utils/prismaErrors';

export function verifyPaystackSignature( 
  req: Request,
  res: Response,
  next: NextFunction
): void {
  const signature = req.headers['x-paystack-signature'];
  if (typeof signature !== 'string' || !req.body || !Buffer.isBuffer(req.body)) {
    res.status(401).json({ error: 'Invalid webhook signature' });
    return;
  }
  const hash = crypto
    .createHmac('sha512', env.PAYSTACK_WEBHOOK_SECRET)
    .update(req.body as Buffer)
    .digest('hex');
  if (hash !== signature) {
    res.status(401).json({ error: 'Invalid webhook signature' });
    return;
  }
  next();
}

type PaystackEvent = {
  event: string;
  data: Record<string, unknown> & {
    reference?: string;
    transfer_code?: string;
    gateway_response?: string;
    amount?: number;
  };
};

export async function handlePaystackWebhook(
  req: Request,
  res: Response
): Promise<void> {
  let event: PaystackEvent;
  try {
    const raw = Buffer.isBuffer(req.body) ? req.body : Buffer.from(JSON.stringify(req.body));
    event = JSON.parse(raw.toString('utf8')) as PaystackEvent;
  } catch {
    res.status(400).json({ error: 'Invalid JSON' });
    return;
  }

  const kind = event.event;

  try {
    switch (kind) {
      case 'charge.success':
        await handleChargeSuccess(event);
        break;
      case 'transfer.success':
        await handleTransferSuccess(event);
        break;
      case 'transfer.failed':
      case 'transfer.reversed':
        await handleTransferFailure(event);
        break;
      default:
        break;
    }
  } catch (e) {
    console.error(e);
    res.status(500).json({ error: 'Webhook processing failed' });
    return;
  }

  res.sendStatus(200);
}

function idemKeyFor(event: PaystackEvent): string {
  const ref = event.data.reference;
  if (typeof ref === 'string' && ref.length > 0) {
    return `${event.event}:${ref}`;
  }
  const tc = event.data.transfer_code;
  if (typeof tc === 'string' && tc.length > 0) {
    return `${event.event}:${tc}`;
  }
  return `${event.event}:${JSON.stringify(event.data)}`;
}

async function handleChargeSuccess(event: PaystackEvent): Promise<void> {
  const reference = event.data.reference;
  if (typeof reference !== 'string') {
    return;
  }

  const pending = await prisma.transaction.findUnique({
    where: { paystackReference: reference },
  });
  if (!pending || pending.status !== 'PENDING') {
    return;
  }

  const key = idemKeyFor(event);

  try {
    await prisma.$transaction(async (tx: Prisma.TransactionClient) => {
      await tx.idempotencyKey.create({ data: { key } });

      const transaction = await tx.transaction.findUnique({
        where: { paystackReference: reference },
        include: { user: { include: { wallet: true } } },
      });

      if (!transaction?.user.wallet) {
        throw new Error('Wallet missing for deposit');
      }

      const updatedWallet = await tx.wallet.update({
        where: { userId: transaction.userId },
        data: { balancePesewas: { increment: transaction.amountPesewas } },
      });

      await tx.transaction.update({
        where: { id: transaction.id },
        data: {
          status: 'SUCCESS',
          balanceAfterPesewas: updatedWallet.balancePesewas,
          metadata: event.data as object,
        },
      });
    });
  } catch (e) {
    if (isPrismaUniqueViolation(e)) {
      return;
    }
    throw e;
  }

  await notifyUser(pending.userId, 'Deposit successful', event.data.amount);
}

async function handleTransferSuccess(event: PaystackEvent): Promise<void> {
  const reference = event.data.reference;
  if (typeof reference !== 'string') {
    return;
  }

  const current = await prisma.transfer.findFirst({
    where: { paystackTransferRef: reference },
  });
  if (!current || current.status !== 'PENDING') {
    return;
  }

  const key = idemKeyFor(event);

  try {
    await prisma.$transaction(async (tx: Prisma.TransactionClient) => {
      await tx.idempotencyKey.create({ data: { key } });
      await tx.transfer.update({
        where: { id: current.id },
        data: { status: 'SUCCESS', resolvedAt: new Date() },
      });
    });
  } catch (e) {
    if (isPrismaUniqueViolation(e)) {
      return;
    }
    throw e;
  }

  await notifyUser(current.userId, 'MoMo transfer successful');
}

async function handleTransferFailure(event: PaystackEvent): Promise<void> {
  const reference = event.data.reference;
  if (typeof reference !== 'string') {
    return;
  }

  const failedStatus = event.event === 'transfer.failed' ? 'FAILED' : 'REVERSED';
  const transactionStatus = failedStatus === 'FAILED' ? 'FAILED' : 'REVERSED';

  const transferRow = await prisma.transfer.findFirst({
    where: { paystackTransferRef: reference },
  });
  if (!transferRow || transferRow.status !== 'PENDING') {
    return;
  }

  const key = idemKeyFor(event);

  try {
    await prisma.$transaction(async (tx: Prisma.TransactionClient) => {
      await tx.idempotencyKey.create({ data: { key } });

      const transfer = await tx.transfer.findUnique({
        where: { id: transferRow.id },
      });
      if (!transfer || transfer.status !== 'PENDING') {
        return;
      }

      await tx.wallet.update({
        where: { userId: transfer.userId },
        data: { balancePesewas: { increment: transfer.amountPesewas } },
      });

      await tx.transfer.update({
        where: { id: transfer.id },
        data: {
          status: failedStatus,
          failureReason:
            (typeof event.data.gateway_response === 'string' && event.data.gateway_response) ||
            'Transfer failed',
          resolvedAt: new Date(),
        },
      });

      if (transfer.transactionId) {
        await tx.transaction.update({
          where: { id: transfer.transactionId },
          data: { status: transactionStatus },
        });
      }
    });
  } catch (e) {
    if (isPrismaUniqueViolation(e)) {
      return;
    }
    throw e;
  }

  await notifyUser(transferRow.userId, 'Transfer failed — funds returned to wallet');
}
