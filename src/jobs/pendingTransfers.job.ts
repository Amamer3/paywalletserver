import cron from 'node-cron';
import { prisma } from '../config/db';
import { finalizeTransferFromPaystack } from './transferSync';

export function startPendingTransfersJob(): void {
  cron.schedule('*/10 * * * *', async () => {
    const cutoff = new Date(Date.now() - 15 * 60 * 1000);
    try {
      const stuck = await prisma.transfer.findMany({
        where: { status: 'PENDING', createdAt: { lt: cutoff } },
      });
      for (const transfer of stuck) {
        await finalizeTransferFromPaystack(transfer);
      }
    } catch (e) {
      console.error('Pending transfers job failed', e);
    }
  });
}
