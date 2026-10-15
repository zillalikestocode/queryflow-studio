import { invoke } from '@tauri-apps/api/core';
import { mockRpc } from './mock';

export type RpcError = {
	code: string;
	message: string;
	details?: Record<string, unknown>;
};

export type ResultColumn = {
	name: string;
	dataType: string;
};

export type ResultSet = {
	columns: ResultColumn[];
	rows: unknown[][];
	rowsAffected: number;
	durationMs: number;
	truncated: boolean;
	/** Statements executed. 0 on the parameterised (single-statement) path. */
	statements: number;
	/** State of the session's hand-driven transaction after this statement. */
	txState?: TxState;
};

/** none: nothing pending. open: changes await commit. failed: a statement
 *  errored inside the transaction; only a rollback gets the session back. */
export type TxState = 'none' | 'open' | 'failed';

export type TableKind =
	| 'table'
	| 'view'
	| 'materialized_view'
	| 'partitioned_table'
	| 'foreign_table';

export type Reference = {
	schema: string;
	table: string;
	column: string;
};

export type Column = {
	name: string;
	dataType: string;
	nullable: boolean;
	default?: string;
	isPrimaryKey: boolean;
	isForeignKey: boolean;
	references?: Reference;
	position: number;
	comment?: string;
};

export type Table = {
	schema: string;
	name: string;
	kind: TableKind;
	columns: Column[];
	/** Planner estimate. -1 means the table has never been analysed. */
	rowCount: number;
	comment?: string;
};

export type Database = {
	name: string;
	version?: string;
	schemas: string[];
	tables: Table[];
};

export type Target = {
	user: string;
	host: string;
	port: number;
	database: string;
};

export type Profile = {
	id: string;
	name: string;
	driverName: string;
	target: Target;
	createdAt: string;
	lastUsedAt?: string;
};

export type HistoryEntry = {
	id: number;
	target: string;
	sql: string;
	startedAt: string;
	durationMs: number;
	rowCount: number;
	rowsAffected: number;
	errorCode?: string;
	errorMessage?: string;
};

export type Filter = {
	column: string;
	op:
		| 'eq'
		| 'neq'
		| 'lt'
		| 'lte'
		| 'gt'
		| 'gte'
		| 'like'
		| 'ilike'
		| 'contains'
		| 'notcontains'
		| 'startswith'
		| 'endswith'
		| 'in'
		| 'notin'
		| 'isnull'
		| 'notnull';
	value?: unknown;
};

export type Session = {
	id: string;
	name: string;
	driverName: string;
	capabilities: string[];
	openedAt: string;
};

export type Call<T> = {
	id: string;
	promise: Promise<T>;
};

/**
 * Outside Tauri there is no Rust bridge and no sidecar, so `invoke` would
 * reject immediately. Falling back to fixtures lets the interface be built
 * and reviewed in a plain browser via `pnpm dev`, which is much faster than
 * rebuilding the desktop shell for every change. The real app always takes
 * the `invoke` path.
 */
const hasBridge = typeof window !== 'undefined' && '__TAURI_INTERNALS__' in window;

export type AccountUser = {
	id: string;
	email: string;
	displayName?: string;
	avatarUrl?: string;
};

export type Entitlement = {
	planId: string;
	tier: string;
	status: string;
	promptCount: number;
	promptLimit: number;
	/** ISO timestamp. Present when access has a known end: cancelled, or a prepaid period. */
	expiresAt?: string;
};

export type Plan = {
	id: string;
	tier: string;
	name: string;
	description: string;
	/** ISO currency -> decimal string. Absent on plans that are not for sale. */
	prices?: Record<string, string>;
	billingInterval?: string;
	/** -1 means unlimited. */
	promptLimitMonthly: number;
};

export type Checkout = {
	url: string;
	checkoutId: string;
};

export type AccountStatus = {
	signedIn: boolean;
	user?: AccountUser;
	entitlement?: Entitlement;
	remaining: number;
	features?: string[];
	offline: boolean;
};

export type Disclosure = {
	tables: string[];
	tableCount: number;
	columnCount: number;
	sampleRows: number;
	includesData: boolean;
	bytes: number;
	truncated: boolean;
	note?: string;
};

export type AiPreview = {
	feature: string;
	input: Record<string, unknown>;
	disclosure: Disclosure;
	summary: string;
};

export type AiResult = {
	result: {
		feature: string;
		model: string;
		data: Record<string, unknown>;
		remaining: number;
		tookMs: number;
	};
	disclosure: Disclosure;
	summary: string;
};

export const usingFixtures = !hasBridge;

export function call<T>(method: string, params: unknown = {}): Call<T> {
	const id = crypto.randomUUID();

	if (!hasBridge) {
		return { id, promise: mockRpc<T>(method, (params ?? {}) as Record<string, unknown>) };
	}
	return { id, promise: invoke<T>('rpc', { id, method, params }) };
}

export function rpc<T>(method: string, params: unknown = {}): Promise<T> {
	return call<T>(method, params).promise;
}

export function asRpcError(err: unknown): RpcError {
	if (typeof err === 'object' && err !== null && 'code' in err && 'message' in err) {
		return err as RpcError;
	}
	return { code: 'internal', message: String(err) };
}
