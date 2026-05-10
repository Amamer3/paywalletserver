import { prisma } from '../../config/db';
import { paystackGet } from '../../config/paystack';
import { AppError } from '../../utils/errors';
import { getBalance } from '../wallet/wallet.service';
import {
  applyDepositChargeSuccess,
  depositChargeIdempotencyKey,
} from './depositFinalize.service';

type PaystackVerifyEnvelope = {
  status: boolean;
  message: string;
  data?: {
    status?: string;
    reference?: string;
    amount?: number;
    currency?: string;
  };
};

export async function verifyDepositAndCredit(params: {
  userId: string;
  reference: string;
}): Promise<{
  outcome: 'credited' | 'already_success' | 'still_pending' | 'failed_on_paystack';
  balancePesewas: number;
  balanceGHS: string;
  formatted: string;
}> {
  const row = await prisma.transaction.findFirst({
    where: {
      userId: params.userId,
      paystackReference: params.reference,
      type: 'DEPOSIT',
    },
  });

  if (!row) {
    throw new AppError(404, 'Deposit not found for this reference');
  }

  if (row.status === 'SUCCESS') {
    const bal = await getBalance(params.userId);
    return { outcome: 'already_success', ...bal };
  }

  if (row.status !== 'PENDING') {
    throw new AppError(400, 'Deposit cannot be verified in its current state');
  }

  const encodedRef = encodeURIComponent(params.reference);
  const envelope = await paystackGet<PaystackVerifyEnvelope>(
    `/transaction/verify/${encodedRef}`
  );

  if (!envelope.status || !envelope.data) {
    throw new AppError(502, envelope.message || 'Paystack verification failed');
  }

  const d = envelope.data;
  if (d.reference !== params.reference) {
    throw new AppError(502, 'Paystack reference mismatch');
  }

  if (d.status !== 'success') {
    const bal = await getBalance(params.userId);
    return {
      outcome: d.status === 'failed' ? 'failed_on_paystack' : 'still_pending',
      ...bal,
    };
  }

  if (d.currency && d.currency !== 'GHS') {
    throw new AppError(400, 'Unexpected currency from Paystack');
  }

  if (typeof d.amount !== 'number' || d.amount !== row.amountPesewas) {
    throw new AppError(409, 'Verified amount does not match pending deposit');
  }

  const apply = await applyDepositChargeSuccess({
    reference: params.reference,
    metadata: d as object,
    idempotencyKey: depositChargeIdempotencyKey(params.reference),
  });

  if (apply.status === 'noop') {
    const bal = await getBalance(params.userId);
    return { outcome: 'already_success', ...bal };
  }

  if (apply.status === 'duplicate') {
    const bal = await getBalance(params.userId);
    return { outcome: 'already_success', ...bal };
  }

  const bal = await getBalance(params.userId);
  return { outcome: 'credited', ...bal };
}
