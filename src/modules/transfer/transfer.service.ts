import type { Prisma } from '@prisma/client';
import { prisma } from '../../config/db';
import type { MomoNetwork, TransactionStatus, TransferStatus } from '../../types/prismaEnums';
import { paystackPost } from '../../config/paystack';
import { AppError } from '../../utils/errors';
import { isValidAmountPesewas, toPesewas } from '../../utils/money';

const MIN_TRANSFER = 100;

function momoBankCode(network: MomoNetwork): string {
  switch (network) {
    case 'MTN':
      return 'MTN';
    case 'TELECEL':
      // Paystack Ghana: Telecel MoMo still uses legacy Vodafone carrier code.
      return 'VOD';
    case 'AIRTELTIGO':
      return 'ATL';
    default:
      return 'MTN';
  }
}

type PaystackEnvelope<T> = { status: boolean; message: string; data: T };

export async function initiateTransfer(input: {
  userId: string;
  amountGHS: string;
  momoNumber: string;
  momoNetwork: MomoNetwork;
}): Promise<{ transferId: string; status: TransferStatus }> {
  const amountPesewas = toPesewas(input.amountGHS);
  if (!isValidAmountPesewas(amountPesewas)) {
    throw new AppError(400, 'Amount must be between GHS 1.00 and GHS 10,000.00');
  }
  if (amountPesewas < MIN_TRANSFER) {
    throw new AppError(400, 'Minimum transfer is GHS 1.00');
  }

  const reference = `TRF_${input.userId}_${Date.now()}`;

  const user = await prisma.user.findUnique({
    where: { id: input.userId },
    include: { wallet: true },
  });
  if (!user?.wallet) {
    throw new AppError(404, 'Wallet not found');
  }
  if (user.wallet.balancePesewas < amountPesewas) {
    throw new AppError(400, 'Insufficient wallet balance');
  }

  let transferId = '';

  await prisma.$transaction(async (tx: Prisma.TransactionClient) => {
    const updatedWallet = await tx.wallet.update({
      where: { userId: input.userId },
      data: { balancePesewas: { decrement: amountPesewas } },
    });

    const transaction = await tx.transaction.create({
      data: {
        userId: input.userId,
        type: 'WITHDRAWAL',
        amountPesewas,
        status: 'PENDING',
        balanceAfterPesewas: updatedWallet.balancePesewas,
        paystackReference: reference,
        description: `MoMo transfer to ${input.momoNumber}`,
      },
    });

    const transfer = await tx.transfer.create({
      data: {
        userId: input.userId,
        amountPesewas,
        momoNumber: input.momoNumber,
        momoNetwork: input.momoNetwork,
        status: 'INITIATED',
        paystackTransferRef: reference,
        transactionId: transaction.id,
      },
    });
    transferId = transfer.id;
  });

  try {
    const recipientRes = await paystackPost<
      PaystackEnvelope<{ recipient_code: string }>
    >('/transferrecipient', {
      type: 'mobile_money',
      name: user.fullName,
      account_number: input.momoNumber,
      bank_code: momoBankCode(input.momoNetwork),
      currency: 'GHS',
    });

    if (!recipientRes.status || !recipientRes.data?.recipient_code) {
      throw new Error(recipientRes.message ?? 'Recipient creation failed');
    }

    const recipientCode = recipientRes.data.recipient_code;

    const transferRes = await paystackPost<
      PaystackEnvelope<{ transfer_code: string; reference?: string }>
    >('/transfer', {
      source: 'balance',
      amount: amountPesewas,
      recipient: recipientCode,
      reference,
      reason: 'PayWallet MoMo withdrawal',
    });

    if (!transferRes.status || !transferRes.data?.transfer_code) {
      throw new Error(transferRes.message ?? 'Transfer initiation failed');
    }

    await prisma.transfer.update({
      where: { id: transferId },
      data: {
        recipientCode,
        transferCode: transferRes.data.transfer_code,
        status: 'PENDING',
      },
    });

    return { transferId, status: 'PENDING' as TransferStatus };
  } catch (e) {
    await prisma.$transaction(async (tx: Prisma.TransactionClient) => {
      const tr = await tx.transfer.findUnique({ where: { id: transferId } });
      if (!tr?.transactionId) {
        return;
      }
      await tx.wallet.update({
        where: { userId: input.userId },
        data: { balancePesewas: { increment: amountPesewas } },
      });
      await tx.transfer.update({
        where: { id: transferId },
        data: {
          status: 'FAILED',
          failureReason:
            e instanceof Error ? e.message : 'Paystack transfer failed',
          resolvedAt: new Date(),
        },
      });
      await tx.transaction.update({
        where: { id: tr.transactionId },
        data: { status: 'FAILED' satisfies TransactionStatus },
      });
    });
    throw new AppError(
      502,
      e instanceof Error ? e.message : 'Paystack transfer failed'
    );
  }
}

export async function listTransfers(
  userId: string,
  page: number,
  pageSize: number
) {
  const skip = (page - 1) * pageSize;
  const [items, total] = await prisma.$transaction([
    prisma.transfer.findMany({
      where: { userId },
      orderBy: { createdAt: 'desc' },
      skip,
      take: pageSize,
    }),
    prisma.transfer.count({ where: { userId } }),
  ]);
  return { items, total, page, pageSize };
}

export async function getTransfer(userId: string, id: string) {
  const t = await prisma.transfer.findFirst({
    where: { id, userId },
  });
  if (!t) {
    throw new AppError(404, 'Transfer not found');
  }
  return t;
}
