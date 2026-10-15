import type { Filter } from './rpc';

export type OperatorKind = 'value' | 'list' | 'none';

export type Operator = {
	op: Filter['op'];
	label: string;
	kind: OperatorKind;
	/** Only offered for columns whose values are text-like. */
	textOnly?: boolean;
};

/**
 * The operators a person can pick, in the order they are most reached for.
 * `kind` decides what the panel asks for next: one value, a list, or nothing.
 *
 * Exact match leads because it is what people look for first, and calling it
 * "equals" rather than "is" is what makes it findable.
 */
export const OPERATORS: Operator[] = [
	{ op: 'eq', label: 'equals', kind: 'value' },
	{ op: 'neq', label: 'not equals', kind: 'value' },
	{ op: 'contains', label: 'contains', kind: 'value' },
	{ op: 'notcontains', label: 'does not contain', kind: 'value' },
	{ op: 'startswith', label: 'starts with', kind: 'value', textOnly: true },
	{ op: 'endswith', label: 'ends with', kind: 'value', textOnly: true },
	{ op: 'gt', label: 'greater than', kind: 'value' },
	{ op: 'gte', label: 'greater or equal', kind: 'value' },
	{ op: 'lt', label: 'less than', kind: 'value' },
	{ op: 'lte', label: 'less or equal', kind: 'value' },
	{ op: 'in', label: 'in', kind: 'list' },
	{ op: 'notin', label: 'not in', kind: 'list' },
	{ op: 'isnull', label: 'is null', kind: 'none' },
	{ op: 'notnull', label: 'is not null', kind: 'none' }
];

export function operatorFor(op: Filter['op']): Operator {
	return OPERATORS.find((o) => o.op === op) ?? OPERATORS[0];
}

export function kindOfOperator(op: Filter['op']): OperatorKind {
	return operatorFor(op).kind;
}

/** A list is entered as comma-separated text, which is how people type one. */
export function parseList(raw: string): string[] {
	return raw
		.split(',')
		.map((part) => part.trim())
		.filter(Boolean);
}

export function formatList(value: unknown): string {
	return Array.isArray(value) ? value.join(', ') : String(value ?? '');
}

export function describeFilter(filter: Filter): string {
	const label = operatorFor(filter.op).label;

	switch (kindOfOperator(filter.op)) {
		case 'none':
			return `${filter.column} ${label}`;
		case 'list':
			return `${filter.column} ${label} (${formatList(filter.value)})`;
		default:
			return `${filter.column} ${label} ${filter.value}`;
	}
}

export function summarise(filters: Filter[]): string {
	if (filters.length === 0) return '';
	if (filters.length === 1) return describeFilter(filters[0]);
	return `${describeFilter(filters[0])} +${filters.length - 1} more`;
}

/** Empty values make a condition meaningless, so they are dropped on apply. */
export function isComplete(filter: Filter): boolean {
	switch (kindOfOperator(filter.op)) {
		case 'none':
			return true;
		case 'list':
			return Array.isArray(filter.value) && filter.value.length > 0;
		default:
			return String(filter.value ?? '').trim() !== '';
	}
}
