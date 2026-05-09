import type { NextFunction, Request, Response } from 'express';
import { AppError } from '../utils/errors';

export function requireAdmin(req: Request, _res: Response, next: NextFunction): void {
  if (!req.user || req.user.role !== 'ADMIN') {
    next(new AppError(403, 'Admin only'));
    return;
  }
  next();
}
