import type { Prisma } from '@prisma/client';
import { prisma } from '../config/db';
import { paystackGet } from '../config/paystack';
import { sendAdminAlert } from '../utils/notify';

/** Fields required by Paystack transfer reconciliation (matches Prisma `Transfer`). */
export type TransferSyncInput = {
  id: string;
  userId: string;
  amountPesewas: number;
  transferCode: string | null;
  createdAt: Date;
  transactionId: string | null;
};

type PaystackTransferResponse = {
  status: boolean; 
  data?: {
    status?: string;
  };
};

export async function finalizeTransferFromPaystack(transfer: TransferSyncInput): Promise<void> {
  if (!transfer.transferCode) {
    return;
  }

  const url = `/transfer/${encodeURIComponent(transfer.transferCode)}`;
  const body = await paystackGet<PaystackTransferResponse>(url);

  const rawStatus = body.data?.status?.toLowerCase();
  if (!rawStatus || rawStatus === 'pending') {
    const age = Date.now() - transfer.createdAt.getTime();
    if (age > 30 * 60 * 1000) {
      await sendAdminAlert(`Transfer ${transfer.id} stuck for 30+ minutes`);
    }
    return;
  }

  if (rawStatus === 'success') {
    await prisma.transfer.update({
      where: { id: transfer.id },
      data: { status: 'SUCCESS', resolvedAt: new Date() },
    });
    return;
  }

  if (rawStatus === 'failed' || rawStatus === 'reversed') {
    const mapped = rawStatus === 'failed' ? 'FAILED' : 'REVERSED';
    const txStatus = rawStatus === 'failed' ? 'FAILED' : 'REVERSED';

    await prisma.$transaction(async (tx: Prisma.TransactionClient) => {
      await tx.wallet.update({
        where: { userId: transfer.userId },
        data: { balancePesewas: { increment: transfer.amountPesewas } },
      });
      await tx.transfer.update({
        where: { id: transfer.id },
        data: {
          status: mapped,
          resolvedAt: new Date(),
          failureReason: 'Resolved from Paystack status',
        },
      });
      if (transfer.transactionId) {
        await tx.transaction.update({
          where: { id: transfer.transactionId },
          data: { status: txStatus },
        });
      }
    });
  }
}
