import { prisma } from '../../config/db';
import { env } from '../../config/env';
import { AppError } from '../../utils/errors';
import { isValidAmountPesewas, toPesewas } from '../../utils/money';

export async function initiateDeposit(
  userId: string,
  amountGhs: string
): Promise<{
  reference: string;
  amountPesewas: number;
  publicKey: string;
  email: string;
  currency: 'GHS';
}> {
  const amountPesewas = toPesewas(amountGhs);
  if (!isValidAmountPesewas(amountPesewas)) {
    throw new AppError(400, 'Amount must be between GHS 1.00 and GHS 10,000.00');
  }

  const wallet = await prisma.wallet.findUnique({ where: { userId } });
  if (!wallet) {
    throw new AppError(404, 'Wallet not found');
  }

  const user = await prisma.user.findUnique({
    where: { id: userId },
    select: { email: true },
  });
  if (!user) {
    throw new AppError(404, 'User not found');
  }

  const reference = `DEP_${userId}_${Date.now()}`;

  await prisma.transaction.create({
    data: {
      userId,
      type: 'DEPOSIT',
      amountPesewas,
      status: 'PENDING',
      paystackReference: reference,
      description: 'Card deposit',
      balanceAfterPesewas: wallet.balancePesewas,
    },
  });

  return {
    reference,
    amountPesewas,
    publicKey: env.PAYSTACK_PUBLIC_KEY,
    email: user.email,
    currency: 'GHS',
  };
}
