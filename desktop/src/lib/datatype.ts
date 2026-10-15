export type ValueKind = 'text' | 'number' | 'date' | 'bool' | 'struct' | 'other';

const KINDS: Array<[ValueKind, RegExp]> = [
	['bool', /^bool/],
	['date', /^(date|time|timestamp|interval)/],
	['number', /^(int|serial|smallint|bigint|numeric|decimal|real|double|float|money|oid$)/],
	['struct', /^(json|_|array|record|hstore|xml)/],
	['text', /^(text|varchar|char|bpchar|name|uuid|citext|bytea|inet|cidr|macaddr|enum)/]
];

/**
 * Maps a Postgres type name to a display kind. Values are coloured by kind so a
 * result can be read by shape before it is read by content — the single most
 * useful thing a grid can do for someone scanning unfamiliar data.
 */
export function kindOf(dataType: string): ValueKind {
	const name = dataType.toLowerCase().replace(/^_/, 'array_');

	for (const [kind, pattern] of KINDS) {
		if (pattern.test(name)) return kind;
	}
	return 'other';
}

const GLYPHS: Record<ValueKind, string> = {
	text: 'T',
	number: '#',
	date: 'D',
	bool: 'B',
	struct: '{}',
	other: '·'
};

export function glyphOf(dataType: string): string {
	return GLYPHS[kindOf(dataType)];
}

export function classOf(dataType: string): string {
	return `t-${kindOf(dataType)}`;
}

/**
 * NULL is styled by absence rather than by type: it is the one value whose
 * meaning is the same whatever column it appears in.
 */
export function cellClass(value: unknown, dataType: string): string {
	if (value === null || value === undefined) return 't-null';
	return classOf(dataType);
}

export function renderCell(value: unknown): string {
	if (value === null || value === undefined) return 'null';
	if (typeof value === 'object') return JSON.stringify(value);
	return String(value);
}
