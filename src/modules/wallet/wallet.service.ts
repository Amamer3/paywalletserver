import { prisma } from '../../config/db';
import { AppError } from '../../utils/errors';
import { formatGHS } from '../../utils/money';

export async function getBalance(userId: string): Promise<{
  balancePesewas: number;
  balanceGHS: string; 
  formatted: string;
}> {
  const wallet = await prisma.wallet.findUnique({ where: { userId } });
  if (!wallet) {
    throw new AppError(404, 'Wallet not found');
  }
  return {
    balancePesewas: wallet.balancePesewas,
    balanceGHS: (wallet.balancePesewas / 100).toFixed(2),
    formatted: formatGHS(wallet.balancePesewas),
  };
}

export async function listTransactions(
  userId: string,
  page: number,
  pageSize: number
): Promise<{
  items: Array<{
    id: string;
    type: string;
    amountPesewas: number;
    balanceAfterPesewas: number;
    status: string;
    paystackReference: string | null;
    description: string | null;
    createdAt: Date;
  }>;
  total: number;
  page: number;
  pageSize: number;
}> {
  const skip = (page - 1) * pageSize;
  const [items, total] = await prisma.$transaction([
    prisma.transaction.findMany({
      where: { userId },
      orderBy: { createdAt: 'desc' },
      skip,
      take: pageSize,
      select: {
        id: true,
        type: true,
        amountPesewas: true,
        balanceAfterPesewas: true,
        status: true,
        paystackReference: true,
        description: true,
        createdAt: true,
      },
    }),
    prisma.transaction.count({ where: { userId } }),
  ]);

  return { items, total, page, pageSize };
}
