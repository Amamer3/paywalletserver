import { formatGHS, isValidAmountPesewas, toGHS, toPesewas } from './money';

describe('money', () => {
  it('converts GHS to pesewas', () => {
    expect(toPesewas('10.50')).toBe(1050);
    expect(toPesewas(1)).toBe(100);
  });

  it('formats display', () => {
    expect(toGHS(1050)).toBe('10.50');
    expect(formatGHS(1050)).toBe('GHS 10.50');
  });

  it('validates bounds', () => {
    expect(isValidAmountPesewas(100)).toBe(true);
    expect(isValidAmountPesewas(99)).toBe(false);
    expect(isValidAmountPesewas(1_000_000)).toBe(true);
  });
});
