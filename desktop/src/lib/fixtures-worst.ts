import type { AiSettings, Column, Database, HistoryEntry, Profile, ResultSet, Table } from './rpc';

// Realistic worst-case data for the browser preview, chosen with ?data=…
// Dev only: mock.ts reaches this module behind import.meta.env.DEV. Every
// value is something a real database could hold; Postgres caps identifiers at
// 63 bytes, so that is the longest name used.
export const DATA_MODES = ['demo', 'worst', 'empty', 'one', 'huge'] as const;
export type DataMode = (typeof DATA_MODES)[number];

export function dataMode(): DataMode {
	const raw = new URLSearchParams(location.search).get('data');
	return DATA_MODES.find((m) => m === raw) ?? 'demo';
}

const col = (name: string, dataType: string, position: number, extra: Partial<Column> = {}): Column => ({
	name, dataType, nullable: true, isPrimaryKey: false, isForeignKey: false, position, ...extra
});

const LONG = 'customer_subscription_entitlement_reconciliation_history_2024q4';

const worstTables: Table[] = [
	{ schema: 'northwind_industries_reporting', name: LONG, kind: 'materialized_view', rowCount: 12_845_678_901,
		comment: 'Rebuilt nightly by the reconciliation job; do not query directly during the 02:00 UTC window.',
		columns: [
			col('id', 'uuid', 1, { isPrimaryKey: true, nullable: false }),
			col('billing_contact_email_address_as_entered_at_checkout_unverified', 'character varying(320)', 2),
			col('الاسم', 'text', 3),
			col('Total (incl. VAT) €', 'numeric(38,18)', 4),
			col('last_reconciled_at', 'timestamp(6) without time zone', 5),
			col('raw', 'jsonb', 6),
			col('parent_reconciliation_id', 'uuid', 7, { isForeignKey: true, references: { schema: 'northwind_industries_reporting', table: LONG, column: 'id' } })
		] },
	{ schema: 'public', name: 't', kind: 'table', rowCount: 1, columns: [col('n', 'int4', 1)] },
	{ schema: 'public', name: 'Order Details', kind: 'table', rowCount: 0, columns: [] },
	{ schema: 'public', name: '王秀英', kind: 'foreign_table', rowCount: -1, columns: [col('值', 'text', 1)] }
];

const person = [
	['9f8e7d6c-5b4a-4c3d-8e2f-1a0b9c8d7e6f', 'bartholomew.fitzgerald@northwind-industries-holdings.example.com', 'نور الهدى عبد الرحمن', '12345678901234.567890123456789012', '2026-01-14T09:22:11.123456', { note: 'Line one\nLine two', tags: Array.from({ length: 12 }, (_, i) => `customer-feedback-${i}`) }, null],
	['00000000-0000-0000-0000-000000000000', 'a@b.test', 'Đặng Thị Ngọc Hân', '-42.500000000000000000', '1970-01-01T00:00:00', null, null],
	['1', '', '👩🏽‍💻 Priya', '0', null, {}, '9f8e7d6c-5b4a-4c3d-8e2f-1a0b9c8d7e6f'],
	['2', '<script>alert(1)</script> &amp; **bold**', 'Aleksandra Wiśniewska-Kowalczyk\nLine two', 'NaN', 'infinity', [], null],
	['3', 'Pasted: ' + 'The invoice was disputed because the amount did not match the order. '.repeat(28), '   ', null, null, null, null]
];

const profile = (id: string, name: string, target: Partial<Profile['target']>, days: number | null): Profile => ({
	id, name, driverName: 'postgresql',
	target: { user: 'ada', host: 'localhost', port: 5432, database: 'app', ...target },
	createdAt: new Date(0).toISOString(),
	lastUsedAt: days === null ? undefined : new Date(Date.now() - days * 86_400_000).toISOString()
});

const worstProfiles: Profile[] = [
	profile('W1', 'Northwind Industries — production read replica (eu-central-1), ask Bartholomew first', { user: 'readonly_analytics_service_account', host: 'northwind-prod-replica-2.c9akciq32rwd.eu-central-1.rds.amazonaws.com', database: 'northwind_industries_reporting' }, 31),
	profile('W2', 'q', { host: 'db', database: 'q' }, 800),
	profile('W3', 'نور — قاعدة البيانات', { host: '2001:0db8:85a3:0000:0000:8a2e:0370:7334' }, null)
];

const history = (id: number, sql: string, extra: Partial<HistoryEntry> = {}): HistoryEntry => ({
	id, target: 'northwind_industries_reporting', sql, startedAt: new Date(Date.now() - id * 3_600_000).toISOString(),
	durationMs: 3, rowCount: 1, rowsAffected: -1, ...extra
});

const worstHistory: HistoryEntry[] = [
	history(1, `with recent as (\n  select * from northwind_industries_reporting.${LONG}\n)\nselect * from recent`, { durationMs: 4_623_000, rowCount: 12_845_678 }),
	history(2, `select "billing_contact_email_address_as_entered_at_checkout_unverified" from x`, { errorCode: 'query_failed', errorMessage: 'column "billing_contact_email_address_as_entered_at_checkout_unverified" does not exist', rowCount: -1 }),
	history(9000, 'begin', { durationMs: 0, rowCount: 0 })
];

const result = (columns: Column[], rows: unknown[][], extra: Partial<ResultSet> = {}): ResultSet => ({
	columns: columns.map((c) => ({ name: c.name, dataType: c.dataType.split('(')[0] })),
	rows, rowsAffected: -1, durationMs: 4_623_000, truncated: true, statements: 1, ...extra
});

const hugeTables: Table[] = Array.from({ length: 1000 }, (_, i) => ({
	schema: i % 2 ? 'public' : 'audit', name: `events_partition_${String(i).padStart(4, '0')}`, kind: 'table', rowCount: i * 1000,
	columns: Array.from({ length: 60 }, (_, c) => col(`attribute_${c}`, c ? 'text' : 'int8', c + 1, { isPrimaryKey: !c }))
}));

const disclosure = { tables: [`northwind_industries_reporting.${LONG}`, 'public.Order Details', 'public.t'], tableCount: 1000, columnCount: 60_000, sampleRows: 0, includesData: false, bytes: 262_144, truncated: true,
	note: 'The schema was too large to send in full, so the tables least related to your question were left out.' };

const worstAi: AiSettings = { configured: true, provider: 'openrouter', model: 'nvidia/llama-3.1-nemotron-ultra-253b-v1-instruct-preview:free' };

function answer(feature: unknown) {
	const long = 'Joins every reconciliation to its parent, then keeps only the rows whose VAT-inclusive total differs from the invoice by more than one cent.';
	const data = feature === 'generate'
		? { sql: `delete from northwind_industries_reporting.${LONG} where "billing_contact_email_address_as_entered_at_checkout_unverified" is null;`, explanation: long, destructive: true, notes: long }
		: feature === 'auto_summarize'
			? { summary: long, columns: worstTables[0].columns.map((c) => ({ name: c.name, description: long, confident: false })), relationships: [`${LONG}.parent_reconciliation_id references ${LONG}.id`] }
			: { summary: long, steps: Array(12).fill(long), warnings: [long, long], destructive: true };
	return { result: { feature, model: worstAi.model, data, tookMs: 58_402 }, disclosure, summary: '1,000 tables, 60,000 columns' };
}

/** Returns undefined for anything the demo fixture should keep answering. */
export function worstFixture(mode: DataMode, method: string, params: Record<string, unknown>, demo: Database): unknown {
	const tables = { worst: worstTables, empty: [], one: worstTables.slice(1, 2), huge: hugeTables, demo: demo.tables }[mode];
	const table = tables.find((t) => t.schema === params.schema && t.name === params.table) ?? tables[0];

	switch (method) {
		case 'introspect':
			return { name: mode === 'worst' ? 'northwind_industries_reporting' : 'app', version: '18.4', schemas: [...new Set(tables.map((t) => t.schema))], tables };
		case 'list_saved_connections':
			return { worst: worstProfiles, empty: [], one: [profile('O', 'Local', {}, 30)], huge: Array.from({ length: 200 }, (_, i) => profile(`H${i}`, `Tenant ${i}`, { database: `tenant_${i}` }, i)), demo: [] }[mode];
		case 'list_history':
			return { worst: worstHistory, empty: [], one: worstHistory.slice(2), huge: Array.from({ length: 1000 }, (_, i) => history(i + 1, `select * from events_partition_${i}`)), demo: [] }[mode];
		case 'execute':
		case 'fetch_rows':
			if (mode === 'worst') {
				if (/fail/i.test(String(params.sql ?? ''))) throw { code: 'query_failed', message: `column "billing_contact_email_address_as_entered_at_checkout_unverified" of relation "${LONG}" does not exist`, details: { sqlstate: '42703', hint: 'Perhaps you meant to reference the column "billing_contact_email".' } };
				// An unaliased join repeats a column name, which a table never does.
				return method === 'execute'
					? result([...worstTables[0].columns, col('id', 'uuid', 8)], person.map((row) => [...row, row[0]]))
					: result(worstTables[0].columns, person);
			}
			if (mode === 'empty') return result(demo.tables[0].columns, [], { truncated: false, durationMs: 1 });
			if (mode === 'one') return result(table.columns, [[1]], { truncated: false, durationMs: 1 });
			return result(table.columns, Array.from({ length: Number(params.limit) || 1000 }, (_, r) => table.columns.map((_, c) => (c ? `value-${r}-${c}` : r))));
		case 'ai_settings_get':
			return mode === 'worst' ? worstAi : undefined;
		case 'ai_preview':
			return mode === 'worst' ? { feature: params.feature, input: {}, disclosure, summary: '1,000 tables, 60,000 columns' } : undefined;
		case 'ai_run':
			return mode === 'worst' ? answer(params.feature) : undefined;
	}
}
