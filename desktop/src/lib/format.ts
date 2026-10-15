const SCALES = [
	['B', 1e9],
	['M', 1e6],
	['k', 1e3]
] as const;

/**
 * Compact row counts. Postgres reports -1 for a table that has never been
 * analysed, which is not the same claim as 0, so it is never shown as a number.
 */
export function compactCount(n: number): string {
	if (n < 0) return 'unknown';

	for (const [suffix, size] of SCALES) {
		if (n >= size) {
			const scaled = n / size;
			return `${scaled >= 100 ? Math.round(scaled) : Number(scaled.toFixed(1))}${suffix}`;
		}
	}
	return String(n);
}

export function pageRange(offset: number, shown: number): string {
	if (shown === 0) return 'no rows';
	return `${(offset + 1).toLocaleString()}–${(offset + shown).toLocaleString()}`;
}
