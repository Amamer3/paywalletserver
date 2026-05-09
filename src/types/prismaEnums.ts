/**
 * Mirrors enums in prisma/schema.prisma.
 * Use these for TypeScript types so the IDE does not depend on generated `@prisma/client` exports.
 * Run `npx prisma generate` before runtime — values must stay aligned with the schema.
 */
export type Role = 'USER' | 'ADMIN';

/** Ghana: Telecel replaced Vodafone (same MoMo rails). */
export type MomoNetwork = 'MTN' | 'TELECEL' | 'AIRTELTIGO';

export type TransactionStatus =
  | 'PENDING'
  | 'SUCCESS'
  | 'FAILED'
  | 'REVERSED';

export type TransferStatus =
  | 'INITIATED'
  | 'PENDING'
  | 'SUCCESS'
  | 'FAILED'
  | 'REVERSED';
