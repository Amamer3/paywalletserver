import { prisma } from '../../config/db';
import { AppError } from '../../utils/errors';
import { runReconciliation } from '../../jobs/reconciliation.job';
import { finalizeTransferFromPaystack } from '../../jobs/transferSync';

function startOfUtcDay(d: Date): Date {
  return new Date(Date.UTC(d.getUTCFullYear(), d.getUTCMonth(), d.getUTCDate()));
}

export async function getDashboard(): Promise<{
  todayDepositsPesewas: number;
  todayWithdrawalsPesewas: number;
  pendingTransfers: number;
  totalWalletBalancePesewas: number;
}> {
  const start = startOfUtcDay(new Date());

  const [depAgg, wdAgg, pendingCount, walletSum] = await prisma.$transaction([
    prisma.transaction.aggregate({
      where: {
        type: 'DEPOSIT',
        status: 'SUCCESS',
        createdAt: { gte: start },
      },
      _sum: { amountPesewas: true },
    }),
    prisma.transaction.aggregate({
      where: {
        type: 'WITHDRAWAL',
        status: 'SUCCESS',
        createdAt: { gte: start },
      },
      _sum: { amountPesewas: true },
    }),
    prisma.transfer.count({ where: { status: 'PENDING' } }),
    prisma.wallet.aggregate({
      _sum: { balancePesewas: true },
    }),
  ]);

  return {
    todayDepositsPesewas: depAgg._sum.amountPesewas ?? 0,
    todayWithdrawalsPesewas: wdAgg._sum.amountPesewas ?? 0,
    pendingTransfers: pendingCount,
    totalWalletBalancePesewas: walletSum._sum.balancePesewas ?? 0,
  };
}

export async function listUsers(page: number, pageSize: number) {
  const skip = (page - 1) * pageSize;
  const [items, total] = await prisma.$transaction([
    prisma.user.findMany({
      skip,
      take: pageSize,
      orderBy: { createdAt: 'desc' },
      select: {
        id: true,
        email: true,
        phone: true,
        fullName: true,
        role: true,
        isActive: true,
        createdAt: true,
        wallet: { select: { balancePesewas: true } },
      },
    }),
    prisma.user.count(),
  ]);
  return { items, total, page, pageSize };
}

export async function listReconciliationLogs(page: number, pageSize: number) {
  const skip = (page - 1) * pageSize;
  const [items, total] = await prisma.$transaction([
    prisma.reconciliationLog.findMany({
      orderBy: { checkedAt: 'desc' },
      skip,
      take: pageSize,
    }),
    prisma.reconciliationLog.count(),
  ]);
  return { items, total, page, pageSize };
}

export async function triggerReconciliation(): Promise<void> {
  await runReconciliation();
}

export async function listPendingTransfers() {
  return prisma.transfer.findMany({
    where: { status: 'PENDING' },
    orderBy: { createdAt: 'asc' },
    include: {
      user: { select: { email: true, fullName: true } },
    },
  });
}

export async function resolveTransferById(transferId: string): Promise<void> {
  const transfer = await prisma.transfer.findUnique({ where: { id: transferId } });
  if (!transfer) {
    throw new AppError(404, 'Transfer not found');
  }
  if (transfer.status !== 'PENDING') {
    throw new AppError(400, 'Transfer is not pending');
  }
  await finalizeTransferFromPaystack(transfer);
}

export async function suspendUser(userId: string): Promise<void> {
  const user = await prisma.user.findUnique({ where: { id: userId } });
  if (!user) {
    throw new AppError(404, 'User not found');
  }
  await prisma.user.update({
    where: { id: userId },
    data: { isActive: false },
  });
}
