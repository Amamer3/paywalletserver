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

export async function paystackGet<T>(path: string): Promise<T> {
  const res = await paystack.get<T>(path);
  return res.data;
}

export async function paystackPost<T>(path: string, body: unknown): Promise<T> {
  const res = await paystack.post<T>(path, body);
  return res.data;
}
