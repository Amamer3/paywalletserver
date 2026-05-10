import axios, { type AxiosInstance } from 'axios';
import { env } from './env';

export const paystack: AxiosInstance = axios.create({
  baseURL: 'https://api.paystack.co',
  timeout: 30_000,
  headers: {
    Authorization: `Bearer ${env.PAYSTACK_SECRET_KEY}`,
    'Content-Type': 'application/json',
  },
});

/** Prefer Paystack’s JSON `message` over Axios’s generic “Request failed with status code …”. */
function messageFromPaystackAxiosError(err: unknown): string {
  if (axios.isAxiosError(err)) {
    const raw = err.response?.data;
    if (raw && typeof raw === 'object' && raw !== null && 'message' in raw) {
      const m = (raw as { message: unknown }).message;
      if (typeof m === 'string' && m.trim().length > 0) {
        return m.trim();
      }
    }
    const st = err.response?.status;
    if (typeof st === 'number') {
      return `Paystack HTTP ${st}`;
    }
  }
  if (err instanceof Error) {
    return err.message;
  }
  return 'Paystack request failed';
}

export async function paystackGet<T>(path: string): Promise<T> {
  try {
    const res = await paystack.get<T>(path);
    return res.data;
  } catch (err) {
    throw new Error(messageFromPaystackAxiosError(err));
  }
}

export async function paystackPost<T>(path: string, body: unknown): Promise<T> {
  try {
    const res = await paystack.post<T>(path, body);
    return res.data;
  } catch (err) {
    throw new Error(messageFromPaystackAxiosError(err));
  }
}
