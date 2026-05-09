import type { Request, Response } from 'express';
import { z } from 'zod';
import { asyncHandler } from '../../utils/asyncHandler';
import {
  bootstrapAdmin,
  confirm2FA,
  disable2FA,
  loginUser,
  logout as revokeRefreshToken,
  refreshSession,
  registerUser,
  setup2FA,
  verify2FALogin,
} from './auth.service';

const passwordSchema = z
  .string()
  .min(8)
  .regex(/[A-Z]/, 'Need uppercase')
  .regex(/[0-9]/, 'Need digit')
  .regex(/[^A-Za-z0-9]/, 'Need special character');

const ghPhone = z
  .string()
  .regex(/^(\+233|0)[0-9]{9}$/, 'Invalid Ghana phone number');

export const register = asyncHandler(async (req: Request, res: Response) => {
  const body = z
    .object({
      email: z.string().email(),
      phone: ghPhone,
      fullName: z.string().min(2).max(120),
      password: passwordSchema,
    })
    .parse(req.body);

  const result = await registerUser(body);
  res.status(201).json(result);
});

export const bootstrapAdminHandler = asyncHandler(async (req: Request, res: Response) => {
  const body = z
    .object({
      secret: z.string().min(1),
      email: z.string().email(),
      phone: ghPhone,
      fullName: z.string().min(2).max(120),
      password: passwordSchema,
    })
    .parse(req.body);

  const result = await bootstrapAdmin(body);
  res.status(201).json(result);
});

export const login = asyncHandler(async (req: Request, res: Response) => {
  const body = z
    .object({
      email: z.string().email(),
      password: z.string().min(1),
    })
    .parse(req.body);

  const result = await loginUser(body);
  res.json(result);
});

export const verify2FA = asyncHandler(async (req: Request, res: Response) => {
  const body = z
    .object({
      preAuthToken: z.string().min(1),
      totp: z.string().regex(/^[0-9]{6}$/),
    })
    .parse(req.body);

  const tokens = await verify2FALogin(body);
  res.json(tokens);
});

export const refresh = asyncHandler(async (req: Request, res: Response) => {
  const body = z.object({ refreshToken: z.string().min(1) }).parse(req.body);
  const tokens = await refreshSession(body.refreshToken);
  res.json(tokens);
});

export const logout = asyncHandler(async (req: Request, res: Response) => {
  const body = z.object({ refreshToken: z.string().min(1) }).parse(req.body);
  await revokeRefreshToken(body.refreshToken);
  res.status(204).send();
});

export const setup2fa = asyncHandler(async (req: Request, res: Response) => {
  if (!req.user) {
    res.status(401).json({ error: 'Unauthorized' });
    return;
  }
  const data = await setup2FA(req.user.id);
  res.json(data);
});

export const confirm2fa = asyncHandler(async (req: Request, res: Response) => {
  if (!req.user) {
    res.status(401).json({ error: 'Unauthorized' });
    return;
  }
  const body = z.object({ totp: z.string().regex(/^[0-9]{6}$/) }).parse(req.body);
  await confirm2FA(req.user.id, body.totp);
  res.json({ message: 'Two-factor authentication enabled' });
});

export const disable2fa = asyncHandler(async (req: Request, res: Response) => {
  if (!req.user) {
    res.status(401).json({ error: 'Unauthorized' });
    return;
  }
  const body = z.object({ totp: z.string().regex(/^[0-9]{6}$/) }).parse(req.body);
  await disable2FA(req.user.id, body.totp);
  res.json({ message: 'Two-factor authentication disabled' });
});
