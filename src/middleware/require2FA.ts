import type { NextFunction, Request, Response } from 'express';
import { prisma } from '../config/db';
import { AppError } from '../utils/errors';

export async function require2FA(req: Request, _res: Response, next: NextFunction): Promise<void> {
  if (!req.user) {
    next(new AppError(401, 'Unauthorized'));
    return;
  }
  const user = await prisma.user.findUnique({
    where: { id: req.user.id },
    select: { twoFAEnabled: true, twoFAVerified: true, isActive: true },
  });
  if (!user?.isActive) {
    next(new AppError(403, 'Account inactive'));
    return;
  }
  if (!user.twoFAEnabled || !user.twoFAVerified) {
    next(new AppError(403, 'Two-factor authentication setup required'));
    return;
  }
  req.user.twoFAVerified = true;
  next();
}
