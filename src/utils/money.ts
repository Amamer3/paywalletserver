/** All storage and API math uses integer pesewas. */

export function toPesewas(ghs: string | number): number {
  const n = typeof ghs === 'string' ? parseFloat(ghs) : ghs;
  if (Number.isNaN(n)) {
    throw new Error('Invalid amount');
  }
  return Math.round(n * 100);
}

export function toGHS(pesewas: number): string {
  return (pesewas / 100).toFixed(2);
}

export function formatGHS(pesewas: number): string {
  return `GHS ${toGHS(pesewas)}`;
}

export function isValidAmountPesewas(pesewas: number): boolean {
  return Number.isInteger(pesewas) && pesewas >= 100 && pesewas <= 1_000_000;
}
