import jwt, { type SignOptions } from 'jsonwebtoken';
import { env } from '../config/env';
import type { Role } from '../types/prismaEnums';

export type AccessPayload = { sub: string; role: Role; typ: 'access' };
export type PreAuthPayload = { sub: string; typ: 'pre_auth' };

export function signAccessToken(userId: string, role: Role): string {
  const opts: SignOptions = {
    expiresIn: env.JWT_ACCESS_EXPIRES as NonNullable<SignOptions['expiresIn']>,
  };
  return jwt.sign({ sub: userId, role, typ: 'access' }, env.JWT_ACCESS_SECRET, opts);
}

export function signPreAuthToken(userId: string): string {
  const opts: SignOptions = {
    expiresIn: env.JWT_PRE_AUTH_EXPIRES as NonNullable<SignOptions['expiresIn']>,
  };
  return jwt.sign({ sub: userId, typ: 'pre_auth' }, env.JWT_PRE_AUTH_SECRET, opts);
}

export function verifyAccessToken(token: string): AccessPayload {
  const decoded = jwt.verify(token, env.JWT_ACCESS_SECRET) as AccessPayload;
  if (decoded.typ !== 'access') {
    throw new Error('Invalid token type');
  }
  return decoded;
}

export function verifyPreAuthToken(token: string): PreAuthPayload {
  const decoded = jwt.verify(token, env.JWT_PRE_AUTH_SECRET) as PreAuthPayload;
  if (decoded.typ !== 'pre_auth') {
    throw new Error('Invalid token type');
  }
  return decoded;
}
