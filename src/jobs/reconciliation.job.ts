import cron from 'node-cron';
import { prisma } from '../config/db';
import { paystackGet } from '../config/paystack';
import { sendAdminAlert } from '../utils/notify';

type BalanceResponse = {
  status: boolean;
  data?: Array<{ currency: string; balance: number }>;
};

export async function runReconciliation(): Promise<void> {
  const bal = await paystackGet<BalanceResponse>('/balance');
  const ghs = bal.data?.find((d) => d.currency === 'GHS');
  const paystackBalancePesewas = ghs?.balance ?? 0;

  const result = await prisma.wallet.aggregate({
    _sum: { balancePesewas: true },
  });
  const dbTotal = result._sum.balancePesewas ?? 0;
  const discrepancy = paystackBalancePesewas - dbTotal;
  const flagged = Math.abs(discrepancy) > 0;

  await prisma.reconciliationLog.create({
    data: {
      paystackBalancePesewas,
      dbWalletTotalPesewas: dbTotal,
      discrepancyPesewas: discrepancy,
      flagged,
    },
  });

  if (flagged) {
    await sendAdminAlert(
      `RECONCILIATION ALERT: Discrepancy of ${discrepancy} pesewas detected`
    );
  }
}

export function startReconciliationJob(): void {
  cron.schedule('0 2 * * *', async () => {
    try {
      await runReconciliation();
    } catch (e) {
      console.error('Reconciliation job failed', e);
      await sendAdminAlert(
        `Reconciliation job error: ${e instanceof Error ? e.message : String(e)}`
      );
    }
  });
}
