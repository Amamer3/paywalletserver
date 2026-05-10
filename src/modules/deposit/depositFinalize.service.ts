import type { Prisma } from '@prisma/client';
import { prisma } from '../../config/db';
import { isPrismaUniqueViolation } from '../../utils/prismaErrors';

export type DepositFinalizeResult =
  | { status: 'credited'; userId: string }
  | { status: 'noop' }
  | { status: 'duplicate' };

/** Same pattern as webhook `idemKeyFor` for charge.success events. */
export function depositChargeIdempotencyKey(reference: string): string {
  return `charge.success:${reference}`;
}

/**
 * Credits wallet for a successful Paystack charge when our row is still PENDING.
 * Used by webhook and by POST /api/deposit/verify (for local dev / missed webhooks).
 */
export async function applyDepositChargeSuccess(params: {
  reference: string;
  metadata: Prisma.InputJsonValue;
  idempotencyKey: string;
}): Promise<DepositFinalizeResult> {
  const pending = await prisma.transaction.findUnique({
    where: { paystackReference: params.reference },
  });
  if (!pending || pending.status !== 'PENDING' || pending.type !== 'DEPOSIT') {
    return { status: 'noop' };
  }

  try {
    let creditedUserId: string | undefined;

    await prisma.$transaction(async (tx: Prisma.TransactionClient) => {
      await tx.idempotencyKey.create({ data: { key: params.idempotencyKey } });

      const transaction = await tx.transaction.findUnique({
        where: { paystackReference: params.reference },
        include: { user: { include: { wallet: true } } },
      });

      if (!transaction?.user.wallet) {
        throw new Error('Wallet missing for deposit');
      }

      creditedUserId = transaction.userId;

      const updatedWallet = await tx.wallet.update({
        where: { userId: transaction.userId },
        data: { balancePesewas: { increment: transaction.amountPesewas } },
      });

      await tx.transaction.update({
        where: { id: transaction.id },
        data: {
          status: 'SUCCESS',
          balanceAfterPesewas: updatedWallet.balancePesewas,
          metadata: params.metadata,
        },
      });
    });

    return { status: 'credited', userId: creditedUserId! };
  } catch (e) {
    if (isPrismaUniqueViolation(e)) {
      return { status: 'duplicate' };
    }
    throw e;
  }
}
