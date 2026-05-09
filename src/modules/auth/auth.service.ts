import crypto from 'node:crypto';
import bcrypt from 'bcrypt';
import speakeasy from 'speakeasy';
import QRCode from 'qrcode';
import type { Role } from '../../types/prismaEnums';
import { prisma } from '../../config/db';
import { env } from '../../config/env';
import { AppError } from '../../utils/errors';
import { signAccessToken, signPreAuthToken, verifyPreAuthToken } from '../../utils/jwt';
import { encryptSecret, decryptSecret } from '../../utils/totpCrypto';

const BCRYPT_ROUNDS = 12;
const MAX_TOTP_FAILS = 5;
const LOCK_MINUTES = 15;

function refreshExpiryDate(): Date {
  const m = /^(\d+)(m|h|d)$/i.exec(env.JWT_REFRESH_EXPIRES.trim());
  if (!m) {
    return new Date(Date.now() + 7 * 24 * 60 * 60 * 1000);
  }
  const n = parseInt(m[1], 10);
  const unit = m[2].toLowerCase();
  const ms =
    unit === 'm'
      ? n * 60 * 1000
      : unit === 'h'
        ? n * 3600 * 1000
        : n * 86400 * 1000;
  return new Date(Date.now() + ms);
}

function randomRefreshToken(): string {
  return crypto.randomBytes(48).toString('hex');
}

export async function registerUser(input: {
  email: string;
  phone: string;
  fullName: string;
  password: string;
}): Promise<{ userId: string; message: string }> {
  const passwordHash = await bcrypt.hash(input.password, BCRYPT_ROUNDS);
  const role: Role =
    env.ADMIN_EMAIL && input.email.toLowerCase() === env.ADMIN_EMAIL.toLowerCase()
      ? 'ADMIN'
      : 'USER';

  try {
    const user = await prisma.user.create({
      data: {
        email: input.email.toLowerCase(),
        phone: input.phone,
        fullName: input.fullName,
        passwordHash,
        role,
        wallet: { create: { balancePesewas: 0 } },
      },
      select: { id: true },
    });
    return {
      userId: user.id,
      message: 'Registered. Set up two-factor authentication before your first deposit.',
    };
  } catch (e: unknown) {
    const code = typeof e === 'object' && e && 'code' in e ? String((e as { code: string }).code) : '';
    if (code === 'P2002') {
      throw new AppError(409, 'Email or phone already registered');
    }
    throw e;
  }
}

export async function loginUser(input: {
  email: string;
  password: string;
}): Promise<
  | { requires2FA: true; preAuthToken: string }
  | { requires2FA: false; accessToken: string; refreshToken: string }
> {
  const user = await prisma.user.findUnique({
    where: { email: input.email.toLowerCase() },
  });
  if (!user || !user.isActive) {
    throw new AppError(401, 'Invalid credentials');
  }
  const ok = await bcrypt.compare(input.password, user.passwordHash);
  if (!ok) {
    throw new AppError(401, 'Invalid credentials');
  }

  if (user.twoFAEnabled && user.twoFAVerified) {
    return {
      requires2FA: true,
      preAuthToken: signPreAuthToken(user.id),
    };
  }

  const refreshToken = randomRefreshToken();
  const expiresAt = refreshExpiryDate();
  await prisma.refreshToken.create({
    data: { userId: user.id, token: refreshToken, expiresAt },
  });

  return {
    requires2FA: false,
    accessToken: signAccessToken(user.id, user.role),
    refreshToken,
  };
}

export async function verify2FALogin(input: {
  preAuthToken: string;
  totp: string;
}): Promise<{ accessToken: string; refreshToken: string }> {
  let userId: string;
  try {
    const payload = verifyPreAuthToken(input.preAuthToken);
    userId = payload.sub;
  } catch {
    throw new AppError(401, 'Invalid or expired pre-auth token');
  }

  const user = await prisma.user.findUnique({ where: { id: userId } });
  if (!user || !user.isActive || !user.twoFASecret || !user.twoFAEnabled) {
    throw new AppError(401, 'Two-factor authentication not configured');
  }

  if (user.totpLockedUntil && user.totpLockedUntil > new Date()) {
    throw new AppError(429, 'Too many attempts. Try again later.');
  }

  const secret = decryptSecret(user.twoFASecret);
  const valid = speakeasy.totp.verify({
    secret,
    encoding: 'base32',
    token: input.totp,
    window: 1,
  });

  if (!valid) {
    const fails = user.totpFailedAttempts + 1;
    const lockedUntil =
      fails >= MAX_TOTP_FAILS ? new Date(Date.now() + LOCK_MINUTES * 60 * 1000) : null;
    await prisma.user.update({
      where: { id: user.id },
      data: {
        totpFailedAttempts: lockedUntil ? 0 : fails,
        totpLockedUntil: lockedUntil,
      },
    });
    if (lockedUntil) {
      throw new AppError(429, 'Too many failed attempts. Locked for 15 minutes.');
    }
    throw new AppError(401, 'Invalid authenticator code');
  }

  await prisma.user.update({
    where: { id: user.id },
    data: { totpFailedAttempts: 0, totpLockedUntil: null },
  });

  const refreshToken = randomRefreshToken();
  const expiresAt = refreshExpiryDate();
  await prisma.refreshToken.create({
    data: { userId: user.id, token: refreshToken, expiresAt },
  });

  return {
    accessToken: signAccessToken(user.id, user.role),
    refreshToken,
  };
}

export async function refreshSession(refreshToken: string): Promise<{
  accessToken: string;
  refreshToken: string;
}> {
  const existing = await prisma.refreshToken.findUnique({
    where: { token: refreshToken },
    include: { user: true },
  });
  if (!existing || existing.expiresAt < new Date() || !existing.user.isActive) {
    throw new AppError(401, 'Invalid refresh token');
  }

  const newToken = randomRefreshToken();
  const expiresAt = refreshExpiryDate();

  await prisma.$transaction([
    prisma.refreshToken.delete({ where: { id: existing.id } }),
    prisma.refreshToken.create({
      data: { userId: existing.userId, token: newToken, expiresAt },
    }),
  ]);

  return {
    accessToken: signAccessToken(existing.user.id, existing.user.role),
    refreshToken: newToken,
  };
}

export async function logout(refreshToken: string): Promise<void> {
  await prisma.refreshToken.deleteMany({ where: { token: refreshToken } });
}

export async function setup2FA(userId: string): Promise<{ otpauthUrl: string; qrDataUrl: string }> {
  const secret = speakeasy.generateSecret({
    name: `PayWallet (${userId.slice(0, 8)})`,
  });

  const encrypted = encryptSecret(secret.base32);
  await prisma.user.update({
    where: { id: userId },
    data: {
      twoFASecret: encrypted,
      twoFAEnabled: false,
      twoFAVerified: false,
    },
  });

  const otpauthUrl = secret.otpauth_url ?? '';
  const qrDataUrl = await QRCode.toDataURL(otpauthUrl);

  return { otpauthUrl, qrDataUrl };
}

export async function confirm2FA(userId: string, totp: string): Promise<void> {
  const user = await prisma.user.findUnique({ where: { id: userId } });
  if (!user?.twoFASecret) {
    throw new AppError(400, 'Run setup-2fa first');
  }
  const plain = decryptSecret(user.twoFASecret);
  const valid = speakeasy.totp.verify({
    secret: plain,
    encoding: 'base32',
    token: totp,
    window: 1,
  });
  if (!valid) {
    throw new AppError(401, 'Invalid authenticator code');
  }
  await prisma.user.update({
    where: { id: userId },
    data: { twoFAEnabled: true, twoFAVerified: true },
  });
}

export async function disable2FA(userId: string, totp: string): Promise<void> {
  const user = await prisma.user.findUnique({ where: { id: userId } });
  if (!user?.twoFASecret || !user.twoFAEnabled) {
    throw new AppError(400, 'Two-factor authentication is not enabled');
  }
  const plain = decryptSecret(user.twoFASecret);
  const valid = speakeasy.totp.verify({
    secret: plain,
    encoding: 'base32',
    token: totp,
    window: 1,
  });
  if (!valid) {
    throw new AppError(401, 'Invalid authenticator code');
  }
  await prisma.user.update({
    where: { id: userId },
    data: {
      twoFAEnabled: false,
      twoFAVerified: false,
      twoFASecret: null,
      totpFailedAttempts: 0,
      totpLockedUntil: null,
    },
  });
}

/** Creates the first ADMIN user when bootstrap is enabled and no admin exists yet. */
export async function bootstrapAdmin(input: {
  secret: string;
  email: string;
  phone: string;
  fullName: string;
  password: string;
}): Promise<{ userId: string; message: string }> {
  if (!env.BOOTSTRAP_ADMIN_SECRET) {
    throw new AppError(503, 'Bootstrap admin is disabled');
  }
  if (input.secret !== env.BOOTSTRAP_ADMIN_SECRET) {
    throw new AppError(403, 'Invalid bootstrap secret');
  }

  const adminCount = await prisma.user.count({ where: { role: 'ADMIN' } });
  if (adminCount > 0) {
    throw new AppError(409, 'An administrator already exists');
  }

  const passwordHash = await bcrypt.hash(input.password, BCRYPT_ROUNDS);

  try {
    const user = await prisma.user.create({
      data: {
        email: input.email.toLowerCase(),
        phone: input.phone,
        fullName: input.fullName,
        passwordHash,
        role: 'ADMIN',
        wallet: { create: { balancePesewas: 0 } },
      },
      select: { id: true },
    });
    return {
      userId: user.id,
      message:
        'Administrator created. Set up two-factor authentication before production use.',
    };
  } catch (e: unknown) {
    const code =
      typeof e === 'object' && e && 'code' in e ? String((e as { code: string }).code) : '';
    if (code === 'P2002') {
      throw new AppError(409, 'Email or phone already registered');
    }
    throw e;
  }
}
