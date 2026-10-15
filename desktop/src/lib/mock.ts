import type {
	AccountStatus,
	Disclosure, Database, HistoryEntry, Profile, ResultSet, Session, TxState } from './rpc';

const session: Session = {
	id: 'MOCK7WQ2H4XKPZ',
	name: 'local',
	driverName: 'postgresql',
	capabilities: [
		'foreign_keys',
		'explain_analyze',
		'transactions',
		'schemas',
		'read_only_tx',
		'ddl',
		'row_comments'
	],
	openedAt: new Date().toISOString()
};

const schema: Database = {
	name: 'commerce',
	version: '18.4',
	schemas: ['public', 'billing', 'audit'],
	tables: [
		{
			schema: 'public',
			name: 'customers',
			kind: 'table',
			rowCount: 48213,
			comment: 'One row per signed-up account',
			columns: [
				{ name: 'id', dataType: 'uuid', nullable: false, isPrimaryKey: true, isForeignKey: false, position: 1 },
				{ name: 'email', dataType: 'character varying(320)', nullable: false, isPrimaryKey: false, isForeignKey: false, position: 2 },
				{ name: 'display_name', dataType: 'text', nullable: true, isPrimaryKey: false, isForeignKey: false, position: 3 },
				{ name: 'country', dataType: 'character(2)', nullable: true, isPrimaryKey: false, isForeignKey: false, position: 4 },
				{ name: 'created_at', dataType: 'timestamp with time zone', nullable: false, default: 'now()', isPrimaryKey: false, isForeignKey: false, position: 5 },
				{ name: 'metadata', dataType: 'jsonb', nullable: true, isPrimaryKey: false, isForeignKey: false, position: 6 }
			]
		},
		{
			schema: 'public',
			name: 'orders',
			kind: 'table',
			rowCount: 1284900,
			columns: [
				{ name: 'id', dataType: 'bigint', nullable: false, isPrimaryKey: true, isForeignKey: false, position: 1 },
				{ name: 'customer_id', dataType: 'uuid', nullable: false, isPrimaryKey: false, isForeignKey: true, references: { schema: 'public', table: 'customers', column: 'id' }, position: 2 },
				{ name: 'status', dataType: 'text', nullable: false, default: "'pending'::text", isPrimaryKey: false, isForeignKey: false, position: 3 },
				{ name: 'total', dataType: 'numeric(12,2)', nullable: false, isPrimaryKey: false, isForeignKey: false, position: 4 },
				{ name: 'placed_at', dataType: 'timestamp with time zone', nullable: false, isPrimaryKey: false, isForeignKey: false, position: 5 }
			]
		},
		{
			schema: 'public',
			name: 'order_lines',
			kind: 'table',
			rowCount: 4920551,
			columns: [
				{ name: 'order_id', dataType: 'bigint', nullable: false, isPrimaryKey: true, isForeignKey: true, references: { schema: 'public', table: 'orders', column: 'id' }, position: 1 },
				{ name: 'line_no', dataType: 'smallint', nullable: false, isPrimaryKey: true, isForeignKey: false, position: 2 },
				{ name: 'sku', dataType: 'character varying(64)', nullable: false, isPrimaryKey: false, isForeignKey: false, position: 3 },
				{ name: 'quantity', dataType: 'integer', nullable: false, default: '1', isPrimaryKey: false, isForeignKey: false, position: 4 },
				{ name: 'unit_price', dataType: 'numeric(12,2)', nullable: false, isPrimaryKey: false, isForeignKey: false, position: 5 }
			]
		},
		{
			schema: 'public',
			name: 'shipping_zones',
			kind: 'table',
			rowCount: -1,
			columns: [
				{ name: 'code', dataType: 'character varying(16)', nullable: false, isPrimaryKey: true, isForeignKey: false, position: 1 },
				{ name: 'label', dataType: 'text', nullable: false, isPrimaryKey: false, isForeignKey: false, position: 2 }
			]
		},
		{
			schema: 'public',
			name: 'active_customers',
			kind: 'view',
			rowCount: -1,
			columns: [
				{ name: 'id', dataType: 'uuid', nullable: true, isPrimaryKey: false, isForeignKey: false, position: 1 },
				{ name: 'email', dataType: 'character varying(320)', nullable: true, isPrimaryKey: false, isForeignKey: false, position: 2 },
				{ name: 'orders', dataType: 'bigint', nullable: true, isPrimaryKey: false, isForeignKey: false, position: 3 }
			]
		},
		{
			schema: 'billing',
			name: 'invoices',
			kind: 'table',
			rowCount: 903417,
			columns: [
				{ name: 'id', dataType: 'bigint', nullable: false, isPrimaryKey: true, isForeignKey: false, position: 1 },
				{ name: 'order_id', dataType: 'bigint', nullable: false, isPrimaryKey: false, isForeignKey: true, references: { schema: 'public', table: 'orders', column: 'id' }, position: 2 },
				{ name: 'issued_on', dataType: 'date', nullable: false, isPrimaryKey: false, isForeignKey: false, position: 3 },
				{ name: 'amount_due', dataType: 'numeric(12,2)', nullable: false, isPrimaryKey: false, isForeignKey: false, position: 4 }
			]
		},
		{
			schema: 'billing',
			name: 'payment_events',
			kind: 'table',
			rowCount: 2410,
			columns: [
				{ name: 'id', dataType: 'bigint', nullable: false, isPrimaryKey: true, isForeignKey: false, position: 1 },
				{ name: 'invoice_id', dataType: 'bigint', nullable: true, isPrimaryKey: false, isForeignKey: true, references: { schema: 'billing', table: 'invoices', column: 'id' }, position: 2 },
				{ name: 'kind', dataType: 'text', nullable: false, isPrimaryKey: false, isForeignKey: false, position: 3 },
				{ name: 'payload', dataType: 'jsonb', nullable: true, isPrimaryKey: false, isForeignKey: false, position: 4 }
			]
		},
		{
			schema: 'audit',
			name: 'change_log',
			kind: 'partitioned_table',
			rowCount: 18402993,
			columns: [
				{ name: 'id', dataType: 'bigint', nullable: false, isPrimaryKey: true, isForeignKey: false, position: 1 },
				{ name: 'table_name', dataType: 'text', nullable: false, isPrimaryKey: false, isForeignKey: false, position: 2 },
				{ name: 'changed_at', dataType: 'timestamp with time zone', nullable: false, isPrimaryKey: false, isForeignKey: false, position: 3 }
			]
		}
	]
};

// Mock of the pinned connection's transaction state; see TxState in rpc.ts.
let tx: TxState = 'none';

const sample: ResultSet = {
	columns: [
		{ name: 'id', dataType: 'uuid' },
		{ name: 'email', dataType: 'varchar' },
		{ name: 'display_name', dataType: 'text' },
		{ name: 'country', dataType: 'bpchar' },
		{ name: 'lifetime_value', dataType: 'numeric' },
		{ name: 'created_at', dataType: 'timestamptz' },
		{ name: 'metadata', dataType: 'jsonb' }
	],
	rows: [
		['8f14e45f-ceea-467a-9c1e-2b3a4d5e6f70', 'ada@lovelace.dev', 'Ada Lovelace', 'GB', '18420.50', '2026-01-14T09:22:11+01:00', { tier: 'gold' }],
		['3c59dc04-8e88-4c1f-a9f4-1d2e3b4c5a61', 'grace@hopper.io', 'Grace Hopper', 'US', '9905.00', '2026-01-19T17:04:52+01:00', { tier: 'gold' }],
		['b6d767d2-f8ed-4a71-b9c0-7e6f5d4c3b22', 'alan@turing.uk', null, 'GB', '412.75', '2026-02-02T11:41:07+01:00', null],
		['37693cfc-7480-4a1c-b1f3-0c8d9e2a4b53', 'katherine@nasa.gov', 'Katherine Johnson', 'US', '7204.20', '2026-02-11T08:15:30+01:00', { tier: 'silver' }],
		['1ff1de77-4005-4c0f-9d1e-5a6b7c8d9e04', 'margaret@apollo.dev', 'Margaret Hamilton', 'US', '15380.00', '2026-03-01T14:52:19+01:00', { tier: 'gold' }],
		['8e296a06-7c2e-4f8d-b1a3-9d0e1f2a3b45', 'radia@perlman.net', 'Radia Perlman', 'US', '2280.40', '2026-03-18T19:33:44+01:00', null],
		['4e732ced-3463-4f2b-8c9d-0a1b2c3d4e56', 'barbara@liskov.edu', 'Barbara Liskov', 'US', '3915.10', '2026-04-04T07:28:02+02:00', { tier: 'silver' }],
		['02e74f10-e032-4b8f-a1c2-3d4e5f6a7b87', 'karen@sparck.uk', 'Karen Spärck Jones', 'GB', '640.00', '2026-04-22T12:09:57+02:00', null],
		['33e75ff0-9dd6-4e14-8f2a-1b3c5d7e9f08', 'shafi@goldwasser.il', 'Shafi Goldwasser', 'IL', '11250.90', '2026-05-09T16:47:23+02:00', { tier: 'gold' }],
		['6ea9ab1b-aa0e-4b9f-8e6d-2c4a6b8d0f19', 'jean@bartik.us', 'Jean Bartik', 'US', '830.25', '2026-05-30T21:12:40+02:00', null],
		['34173cb3-8f07-4b9a-b1d2-5e7f9a1c3d20', 'frances@allen.us', 'Frances Allen', 'US', '5602.00', '2026-06-15T10:05:16+02:00', { tier: 'silver' }],
		['c16a5320-fa47-4530-b1e4-8f0a2c4e6d31', 'sophie@wilson.uk', 'Sophie Wilson', 'GB', '19740.60', '2026-07-02T13:38:51+02:00', { tier: 'gold' }]
	],
	rowsAffected: -1,
	durationMs: 14,
	truncated: false,
	statements: 1
};

function tableResult(schemaName: string, tableName: string): ResultSet {
	const table = schema.tables.find((t) => t.schema === schemaName && t.name === tableName);
	if (!table) return sample;

	return {
		columns: table.columns.map((c) => ({ name: c.name, dataType: c.dataType.split('(')[0] })),
		rows: sample.rows.slice(0, 9).map((row) => table.columns.map((_, i) => row[i % row.length])),
		rowsAffected: -1,
		durationMs: 9 + Math.floor(Math.random() * 20),
		truncated: false,
		statements: 1
	};
}

let savedProfiles: Profile[] = [
	{
		id: 'PROFILE-LOCAL',
		name: 'Local Postgres',
		driverName: 'postgresql',
		target: { user: 'ada', host: 'localhost', port: 5432, database: 'commerce' },
		createdAt: new Date(Date.now() - 86_400_000 * 12).toISOString(),
		lastUsedAt: new Date(Date.now() - 86_400_000 * 2).toISOString()
	},
	{
		id: 'PROFILE-STAGING',
		name: 'Staging',
		driverName: 'postgresql',
		target: { user: 'app', host: 'db.staging.internal', port: 5432, database: 'commerce' },
		createdAt: new Date(Date.now() - 86_400_000 * 40).toISOString()
	}
];

function fixtureCell(dataType: string, row: number, col: number): unknown {
	if (row % 17 === 3 && col > 1) return null;
	if (/^(int|bigint|smallint|numeric|double|real)/.test(dataType)) return row * 7 + col;
	if (/^bool/.test(dataType)) return row % 2 === 0;
	if (/^(date|time)/.test(dataType))
		return new Date(Date.UTC(2026, 0, 1 + (row % 300))).toISOString();
	if (/^json/.test(dataType)) return { row, tier: row % 3 === 0 ? 'gold' : 'silver' };
	if (/^uuid/.test(dataType))
		return `${(row + 1).toString(16).padStart(8, '0')}-0000-4000-8000-000000000000`;
	return `value-${row}-${col}`;
}

const fixtureHistory: HistoryEntry[] = [
	{ id: 5, target: 'commerce', sql: 'select * from public.customers order by created_at desc', startedAt: new Date(Date.now() - 4 * 60_000).toISOString(), durationMs: 14, rowCount: 100, rowsAffected: -1 },
	{ id: 4, target: 'commerce', sql: 'select count(*) from public.orders where status = \'pending\'', startedAt: new Date(Date.now() - 26 * 60_000).toISOString(), durationMs: 231, rowCount: 1, rowsAffected: -1 },
	{ id: 3, target: 'commerce', sql: 'update public.customers set country = \'GB\' where id = 1', startedAt: new Date(Date.now() - 90 * 60_000).toISOString(), durationMs: 8, rowCount: 0, rowsAffected: 1 },
	{ id: 2, target: 'commerce', sql: 'select * from nope', startedAt: new Date(Date.now() - 26 * 3600_000).toISOString(), durationMs: 2, rowCount: -1, rowsAffected: -1, errorCode: 'unknown_table', errorMessage: 'relation "nope" does not exist' },
	{ id: 1, target: 'commerce', sql: 'select version()', startedAt: new Date(Date.now() - 52 * 3600_000).toISOString(), durationMs: 3, rowCount: 1, rowsAffected: -1 }
];

let account: AccountStatus = { signedIn: false, remaining: 0, offline: false };

function mockDisclosure(withSamples: boolean): Disclosure {
	return withSamples
		? { tables: ['public.customers'], tableCount: 1, columnCount: 6, sampleRows: 5,
			includesData: true, bytes: 2410, truncated: false }
		: { tables: ['audit.change_log', 'billing.invoices', 'public.customers'], tableCount: 8,
			columnCount: 41, sampleRows: 0, includesData: false, bytes: 5120, truncated: false };
}

export async function mockRpc<T>(method: string, params: Record<string, unknown>): Promise<T> {
	await new Promise((resolve) => setTimeout(resolve, 140));

	switch (method) {
		case 'ping':
			return { ok: true } as T;
		case 'connect':
			return session as T;
		case 'disconnect':
			return { ok: true } as T;
		case 'list_connections':
			return [session] as T;
		case 'introspect':
			// A connection whose name mentions "empty" returns no tables, so the
			// empty-database state is reachable in the browser. Fixtures that only
			// cover the happy path hide exactly the bugs users hit first.
			if (String(params.connectionId ?? '').includes('EMPTY')) {
				return { ...schema, name: 'scratch', tables: [] } as T;
			}
			return schema as T;
		case 'cancel':
			return { canceled: true } as T;
		case 'update_row':
			return { rowsAffected: 1 } as T;
		case 'export_csv':
			return { path: String(params.path ?? ''), rows: 128, bytes: 9421 } as T;
		case 'list_history': {
			const needle = String(params.search ?? '').toLowerCase();
			return fixtureHistory.filter((e) => e.sql.toLowerCase().includes(needle)) as T;
		}
		case 'delete_history':
		case 'clear_history':
			return { ok: true } as T;
		case 'list_saved_connections':
			return savedProfiles as T;
		case 'save_connection': {
			const profile: Profile = {
				id: `PROFILE-${savedProfiles.length + 1}`,
				name: String(params.name || 'Untitled'),
				driverName: 'postgresql',
				target: { user: 'ada', host: 'localhost', port: 5432, database: 'commerce' },
				createdAt: new Date().toISOString()
			};
			savedProfiles = [...savedProfiles, profile];
			return profile as T;
		}
		case 'open_saved_connection':
			return session as T;
		case 'rename_saved_connection':
			return { ok: true } as T;
		case 'forget_saved_connection':
			savedProfiles = savedProfiles.filter((p) => p.id !== params.profileId);
			return { ok: true } as T;
		case 'fetch_rows': {
			const limit = Number(params.limit) || 100;
			const offset = Number(params.offset) || 0;
			const table = schema.tables.find(
				(t) => t.schema === params.schema && t.name === params.table
			);
			if (!table) throw { code: 'unknown_table', message: `no table ${params.table}` };

			const filtered = Array.isArray(params.filter) && params.filter.length > 0;
			const total = filtered ? 1 : table.rowCount < 0 ? 40 : Math.min(table.rowCount, 640);
			const columns = table.columns.map((c) => ({
				name: c.name,
				dataType: c.dataType.split('(')[0]
			}));
			const rows: unknown[][] = [];
			for (let i = offset; i < Math.min(offset + limit, total); i++) {
				rows.push(columns.map((c, j) => fixtureCell(c.dataType, i, j)));
			}
			return {
				columns,
				rows,
				rowsAffected: -1,
				durationMs: 6 + Math.floor(Math.random() * 12),
				truncated: offset + rows.length < total,
				statements: 1
			} as T;
		}
		case 'transaction': {
			if (params.action !== 'status') tx = 'none';
			return { txState: tx } as T;
		}
		case 'execute': {
			const sql = String(params.sql ?? '');
			if (params.manualCommit && tx === 'none') tx = 'open';
			if (tx !== 'none' && /fail/i.test(sql)) {
				tx = 'failed';
				throw { code: 'query_failed', message: 'column "fail" does not exist' };
			}
			if (tx === 'failed') {
				throw { code: 'query_failed', message: 'current transaction is aborted, commands ignored until end of transaction block' };
			}
			const match = sql.match(/from\s+"?([\w]+)"?\."?([\w]+)"?/i);
			const result = match ? tableResult(match[1], match[2]) : { ...sample };

			const limit = Number(params.maxRows) || 1000;
			if (result.rows.length > limit) {
				return { ...result, rows: result.rows.slice(0, limit), truncated: true, txState: tx } as T;
			}
			return { ...result, txState: tx } as T;
		}
		case 'account_status':
			return account as T;
		case 'sign_in': {
			account = {
				signedIn: true,
				user: { id: 'demo-user', email: 'you@example.com', displayName: 'Demo account' },
				entitlement: { planId: 'free', tier: 'free', status: 'active', promptCount: 3, promptLimit: 10 },
				remaining: 7,
				features: ['query_explainer', 'auto_summarize'],
				offline: false
			};
			return account as T;
		}
		case 'request_sign_in_code':
			throw { code: 'unavailable', message: 'Email sign-in is not available yet.' };
		case 'verify_sign_in_code':
			throw { code: 'unauthenticated', message: 'That code is not correct.' };
		case 'sign_out':
			account = { signedIn: false, remaining: 0, offline: false };
			return account as T;
		case 'list_plans':
			return {
				plans: [
					{ id: 'free', tier: 'free', name: 'Free', description: 'Explore, query and edit any Postgres database.', promptLimitMonthly: 15 },
					{ id: 'pro_monthly', tier: 'pro', name: 'Pro (Monthly)', description: 'Every AI feature, for one person.', prices: { USD: '10.00', NGN: '16000.00' }, billingInterval: 'monthly', promptLimitMonthly: 500 },
					{ id: 'pro_yearly', tier: 'pro', name: 'Pro (Yearly)', description: 'Every AI feature, for one person.', prices: { USD: '90.00', NGN: '144000.00' }, billingInterval: 'yearly', promptLimitMonthly: 500 },
					{ id: 'enterprise', tier: 'enterprise', name: 'Enterprise', description: 'Custom limits, SSO and a signed agreement.', promptLimitMonthly: -1 }
				]
			} as T;
		case 'start_checkout':
			if (!account.signedIn) throw { code: 'unauthenticated', message: 'Sign in to use this.' };
			// The real flow completes in a browser tab and lands via webhook, which
			// the page notices by polling. Flipping to Pro after a beat lets that
			// poll, the plan section and the cancel flow all be reviewed without a
			// cloud.
			setTimeout(() => {
				account = {
					...account,
					entitlement: { planId: params.planId as string, tier: 'pro', status: 'active', promptCount: 3, promptLimit: 300 },
					remaining: 297
				};
			}, 3000);
			return { url: `https://pay.example.test/checkout/${params.planId}`, checkoutId: 'chk_demo' } as T;
		case 'cancel_subscription': {
			if (!account.signedIn) throw { code: 'unauthenticated', message: 'Sign in to use this.' };
			const ends = new Date(Date.now() + 23 * 86_400_000).toISOString();
			account = {
				...account,
				entitlement: { ...account.entitlement!, status: 'cancelled', expiresAt: ends }
			};
			return account as T;
		}
		case 'ai_preview':
			return {
				feature: params.feature,
				input: {},
				disclosure: mockDisclosure(!!params.includeSamples),
				summary: params.includeSamples ? '1 table, 6 columns, 5 sample rows' : '8 tables, 41 columns'
			} as T;
		case 'ai_run': {
			if (!account.signedIn) throw { code: 'unauthenticated', message: 'Sign in to use this.' };
			// The fixture meter drains one prompt per call and raises the cloud's
			// real quota code at zero, so the upgrade card can be reviewed in a
			// plain browser without a cloud.
			if (account.remaining <= 0)
				throw { code: 'quota_exhausted', message: "You've used all 15 of this month's prompts." };
			account = {
				...account,
				remaining: account.remaining - 1,
				entitlement: account.entitlement && {
					...account.entitlement,
					promptCount: account.entitlement.promptCount + 1
				}
			};
			const data =
				params.feature === 'generate'
					? {
							sql: 'select country, count(*) as customers\nfrom public.customers\ngroup by country\norder by customers desc\nlimit 100;',
							explanation: 'Counts customers per country, largest first.',
							destructive: false,
							notes: 'Assumed country is not null.'
						}
					: params.feature === 'auto_summarize'
						? {
								summary: 'One row per customer account.',
								columns: [
									{ name: 'id', description: 'Primary key.', confident: true },
									{ name: 'metadata', description: 'Free-form JSON; purpose unclear.', confident: false }
								],
								relationships: ['orders.customer_id references customers.id']
							}
						: {
								summary: 'Returns every customer ordered by signup date.',
								steps: ['Scan public.customers', 'Sort by created_at', 'Limit to 100'],
								warnings: ['No index on created_at, so the sort reads the whole table.'],
								destructive: false
							};
			return {
				result: { feature: params.feature, model: 'gpt-4.1', data, remaining: 6, tookMs: 1840 },
				disclosure: mockDisclosure(!!params.includeSamples),
				summary: params.includeSamples ? '1 table, 6 columns, 5 sample rows' : '8 tables, 41 columns'
			} as T;
		}
		default:
			throw { code: 'invalid_request', message: `unknown method "${method}"` };
	}
}
