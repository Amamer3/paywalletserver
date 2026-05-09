import './config/env';
import { createApp } from './app';
import { env } from './config/env';
import { startPendingTransfersJob } from './jobs/pendingTransfers.job';
import { startReconciliationJob } from './jobs/reconciliation.job';

const app = createApp();

if (env.NODE_ENV !== 'test') {
  startReconciliationJob();
  startPendingTransfersJob();
}

app.listen(env.PORT, () => {
  console.info(`PayWallet API listening on port ${env.PORT}`);
});
