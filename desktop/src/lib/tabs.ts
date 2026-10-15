import type { Filter, ResultSet, RpcError, Table } from './rpc';

export type TabKind = 'query' | 'table';

export const PAGE_SIZE = 100;

export type Tab = {
	id: string;
	kind: TabKind;
	title: string;
	/** Breadcrumb parts. Empty for a scratch query, since it has no source. */
	source: string[];

	/** Set only on table tabs — what to page through. */
	ref: { schema: string; table: string } | null;
	offset: number;
	sortBy: string | null;
	desc: boolean;
	filter: Filter[];
	/** Planner estimate from introspection. -1 means never analysed. */
	estimated: number;

	/** Set only on query tabs. */
	sql: string;
	readOnly: boolean;
	maxRows: number;

	result: ResultSet | null;
	error: RpcError | null;
	running: boolean;
	inflightId: string | null;

	/** Pending cell edits: row index → column → new value. Strings, always. */
	edits: Record<number, Record<string, string | null>>;
	saving: boolean;
};

let counter = 0;

function base(): Omit<Tab, 'id' | 'kind' | 'title'> {
	return {
		source: [],
		ref: null,
		offset: 0,
		sortBy: null,
		desc: false,
		filter: [],
		estimated: -1,
		sql: '',
		readOnly: false,
		maxRows: 1000,
		result: null,
		error: null,
		running: false,
		inflightId: null,
		edits: {},
		saving: false
	};
}

export function queryTab(): Tab {
	counter += 1;
	return { ...base(), id: crypto.randomUUID(), kind: 'query', title: `Query ${counter}` };
}

export function tableTab(table: Table, database: string, filter: Filter[] = []): Tab {
	return {
		...base(),
		id: crypto.randomUUID(),
		kind: 'table',
		title: table.name,
		source: [database, table.schema, table.name].filter(Boolean),
		ref: { schema: table.schema, table: table.name },
		estimated: table.rowCount,
		filter
	};
}

export function tableKey(table: Table): string {
	return `${table.schema}.${table.name}`;
}

export function refKey(tab: Tab): string {
	return tab.ref ? `${tab.ref.schema}.${tab.ref.table}` : '';
}
