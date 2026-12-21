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

export function rowCount(n: number): string {
	return `${n.toLocaleString()} ${n === 1 ? 'row' : 'rows'}`;
}

/** 14 ms, 4.6 s, 3m 20s, 1h 17m: two units at most, since the rest is noise. */
export function duration(ms: number): string {
	if (ms < 1000) return `${ms} ms`;
	const seconds = Math.round(ms / 1000);
	if (seconds < 60) return `${(ms / 1000).toFixed(1)} s`;
	const minutes = Math.floor(seconds / 60);
	if (minutes < 60) return `${minutes}m ${seconds % 60}s`;
	return `${Math.floor(minutes / 60)}h ${minutes % 60}m`;
}

const relative = new Intl.RelativeTimeFormat(undefined, { numeric: 'auto' });

/** today, yesterday, 3 days ago, last month, 2 years ago. */
export function daysAgo(days: number): string {
	if (days < 30) return relative.format(-days, 'day');
	if (days < 365) return relative.format(-Math.floor(days / 30), 'month');
	return relative.format(-Math.floor(days / 365), 'year');
}
