import type { Role } from './prismaEnums';

export type AuthUser = {
  id: string;
  role: Role;
  twoFAVerified: boolean;
};

declare global {
  namespace Express {
    interface Request {
      user?: AuthUser;
      rawBody?: Buffer;
    }
  }
}

export {};
