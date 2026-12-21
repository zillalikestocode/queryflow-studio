<script lang="ts">
	import QueryEditor, { DEFAULT_HEIGHT as EDITOR_HEIGHT } from '$lib/components/QueryEditor.svelte';
	import ResultGrid from '$lib/components/ResultGrid.svelte';
	import AskPanel from '$lib/components/AskPanel.svelte';
	import SignInDialog from '$lib/components/SignInDialog.svelte';
	import UpgradeDialog from '$lib/components/UpgradeDialog.svelte';
	import AccountDialog from '$lib/components/AccountDialog.svelte';
	import UpdateToast from '$lib/components/UpdateToast.svelte';
	import Tour from '$lib/components/Tour.svelte';
	import Icon from '$lib/components/Icon.svelte';
	import { PlugSocketIcon, SidebarLeft01Icon } from '@hugeicons/core-free-icons';
	import { checkForUpdate } from '$lib/updater.svelte';
	import Insight from '$lib/components/Insight.svelte';
	import Notice from '$lib/components/Notice.svelte';
	import Sidebar from '$lib/components/Sidebar.svelte';
	import StatusRail from '$lib/components/StatusRail.svelte';
	import TabBar from '$lib/components/TabBar.svelte';
	import Toolbar from '$lib/components/Toolbar.svelte';
	import { ask, save as saveFileDialog } from '@tauri-apps/plugin-dialog';
	import { PAGE_SIZE, queryTab, refKey, tableKey, tableTab, type Tab } from '$lib/tabs';
	import {
		asRpcError,
		usingFixtures,
		call,
		rpc,
		type AccountStatus,
		type AiPreview,
		type Checkout,
		type Plan,
		type AiResult,
		type Database,
		type Filter,
		type HistoryEntry,
		type Profile,
		type ResultSet,
		type RpcError,
		type Session,
		type Table,
		type TxState
	} from '$lib/rpc';

	let dsn = $state('');

	let session = $state<Session | null>(null);
	let schema = $state<Database | null>(null);
	let connecting = $state(false);
	let saving = $state(false);
	let loadingSchema = $state(false);

	let sidebarOpen = $state(true);
	let sidebarWidth = $state(320);
	let editorHeight = $state(EDITOR_HEIGHT);

	// Manual commit is a session-wide setting, not a per-tab one: every query
	// tab shares the session's single pinned connection, so there is only ever
	// one transaction to commit or roll back.
	let manualCommit = $state(false);
	let txState = $state<TxState>('none');

	// Layout preferences belong to the machine, not the connection, so they
	// live in localStorage rather than anything the backend knows about.
	if (typeof localStorage !== 'undefined') {
		sidebarOpen = localStorage.getItem('sidebar.open') !== 'false';
		sidebarWidth = Number(localStorage.getItem('sidebar.width')) || 320;
		editorHeight = Number(localStorage.getItem('editor.height')) || EDITOR_HEIGHT;
		manualCommit = localStorage.getItem('query.manualCommit') === 'true';
	}

	// First-run tour in two parts: the main pane does not exist until a
	// connection does, so the second part waits for the first successful one.
	// Seen-flags are per machine, like the layout prefs above.
	let tour = $state<'connect' | 'work' | null>(null);
	if (typeof localStorage !== 'undefined' && !localStorage.getItem('tour.connect')) tour = 'connect';

	function endTour() {
		if (tour) localStorage.setItem(`tour.${tour}`, 'seen');
		tour = null;
	}

	function offerWorkTour() {
		if (localStorage.getItem('tour.work')) return;
		endTour();
		tour = 'work';
	}

	$effect(() => {
		localStorage.setItem('sidebar.open', String(sidebarOpen));
		localStorage.setItem('sidebar.width', String(sidebarWidth));
		localStorage.setItem('editor.height', String(editorHeight));
		localStorage.setItem('query.manualCommit', String(manualCommit));
	});

	let exported = $state<{ path: string; rows: number } | null>(null);
	let history = $state<HistoryEntry[]>([]);
	let loadingHistory = $state(true);

	let account = $state<AccountStatus | null>(null);
	let accountBusy = $state<string | null>(null);
	let signInId: string | null = null;
	let signInOpen = $state(false);

	let upgradeOpen = $state(false);
	let plans = $state<Plan[]>([]);
	let plansLoading = $state(false);
	let checkoutBusy = $state<string | null>(null);
	let checkout = $state<Checkout | null>(null);
	let upgradeProblem = $state<RpcError | null>(null);
	let upgradePoll: ReturnType<typeof setInterval> | null = null;

	let accountOpen = $state(false);
	let accountProblem = $state<RpcError | null>(null);

	let profiles = $state<Profile[]>([]);
	let loadingProfiles = $state(true);
	let openingId = $state<string | null>(null);

	const first = queryTab();
	let tabs = $state<Tab[]>([first]);
	let activeId = $state<string>(first.id);
	let notice = $state<{ title: string; error: RpcError } | null>(null);

	let active = $derived(tabs.find((t) => t.id === activeId) ?? tabs[0]);

	/**
	 * Resolves the reactive instance for an id. `$state` proxies an object when
	 * it is reached *through* the state, so a reference kept from before the
	 * push is the raw target — writing to it updates the value but fires no
	 * reactivity, which reads as a permanently stuck spinner.
	 */
	function live(id: string): Tab | undefined {
		return tabs.find((t) => t.id === id);
	}

	loadProfiles();
	loadHistory();
	loadAccount();
	// Quiet: a failed check at launch is a console line, never a dialog.
	checkForUpdate(true);

	// Sample rows are only offered when a table is open, because that is the
	// only case where "these rows" means something specific the user can see.
	let askTable = $derived(
		active?.kind === 'table' && active.ref ? `${active.ref.schema}.${active.ref.table}` : null
	);

	function aiParams(question: string, includeSamples: boolean) {
		return {
			connectionId: session?.id ?? '',
			feature: 'generate',
			question,
			schema: active?.kind === 'table' ? active.ref?.schema : undefined,
			table: active?.kind === 'table' ? active.ref?.table : undefined,
			includeSamples
		};
	}

	function aiPreview(question: string, includeSamples: boolean) {
		return rpc<AiPreview>('ai_preview', aiParams(question, includeSamples));
	}

	function aiRun(question: string, includeSamples: boolean) {
		return rpc<AiResult>('ai_run', aiParams(question, includeSamples));
	}

	let insight = $state<AiResult | null>(null);
	let insightError = $state<RpcError | null>(null);
	let insightBusy = $state(false);
	let insightTitle = $state('');

	let aiReady = $derived(!!session && account?.signedIn === true);

	// Explain on a query tab, describe on a table tab. The feature is decided
	// here from what is open, never passed in from a control — same reason the
	// cloud reads it from the registry rather than the request body.
	async function runInsight() {
		if (!active || !session || insightBusy) return;

		const isTable = active.kind === 'table';
		const feature = isTable ? 'auto_summarize' : 'query_explainer';

		insightTitle = isTable ? `Describing ${active.ref?.table ?? 'table'}` : 'Explaining this query';
		insight = null;
		insightError = null;
		insightBusy = true;

		try {
			insight = await rpc<AiResult>('ai_run', {
				connectionId: session.id,
				feature,
				sql: isTable ? undefined : active.sql,
				schema: active.ref?.schema,
				table: active.ref?.table,
				includeSamples: false
			});
		} catch (err) {
			insightError = asRpcError(err);
		} finally {
			insightBusy = false;
		}
	}

	function useSql(sql: string) {
		if (active?.kind === 'query') {
			active.sql = sql;
			return;
		}
		const tab = queryTab();
		tab.sql = sql;
		tabs = [...tabs, tab];
		activeId = tab.id;
	}

	async function loadAccount() {
		try {
			account = await rpc<AccountStatus>('account_status');
		} catch (err) {
			account = { signedIn: false, remaining: 0, offline: false };
			console.error('account status', err);
		}
	}

	/**
	 * Sign-in blocks in the sidecar until the browser comes back, so the call
	 * id is kept and handed to `cancel` — otherwise pressing the button again
	 * would leave the first attempt holding its loopback port for five minutes.
	 */
	async function signIn(provider: 'google') {
		if (accountBusy) return;
		accountBusy = provider;

		const pending = call<AccountStatus>('sign_in', { provider });
		signInId = pending.id;

		try {
			account = await pending.promise;
			signInOpen = false;
		} catch (err) {
			const problem = asRpcError(err);
			if (problem.code !== 'canceled') {
				notice = { title: 'Could not sign in', error: problem };
			}
		} finally {
			accountBusy = null;
			signInId = null;
		}
	}

	// Every upgrade entry point lands here. A signed-out user is sent to sign
	// in first: checkout needs an account to attach the subscription to.
	async function openUpgrade() {
		if (!account?.signedIn) {
			signInOpen = true;
			return;
		}
		upgradeOpen = true;
		upgradeProblem = null;
		checkout = null;
		if (plans.length) return;

		plansLoading = true;
		try {
			plans = (await rpc<{ plans: Plan[] }>('list_plans')).plans;
		} catch (err) {
			upgradeProblem = asRpcError(err);
		} finally {
			plansLoading = false;
		}
	}

	async function startCheckout(planId: string) {
		checkoutBusy = planId;
		upgradeProblem = null;
		try {
			checkout = await rpc<Checkout>('start_checkout', { planId });
			watchForUpgrade();
		} catch (err) {
			upgradeProblem = asRpcError(err);
		} finally {
			checkoutBusy = null;
		}
	}

	// Payment finishes in the browser and reaches the cloud through a webhook,
	// so the only way to notice is to ask again. Every 4s for two minutes
	// covers a slow card form without hammering /v1/me forever if the user
	// abandoned the page; "check now" in the dialog covers the rest.
	function watchForUpgrade() {
		stopWatching();
		const before = account?.entitlement?.planId;
		let ticks = 0;
		upgradePoll = setInterval(async () => {
			ticks += 1;
			await loadAccount();
			if (account?.entitlement?.planId !== before || ticks >= 30) {
				stopWatching();
				if (account?.entitlement?.planId !== before) {
					upgradeOpen = false;
					checkout = null;
				}
			}
		}, 4000);
	}

	function stopWatching() {
		if (upgradePoll) clearInterval(upgradePoll);
		upgradePoll = null;
	}

	function closeUpgrade() {
		upgradeOpen = false;
		checkout = null;
		stopWatching();
	}

	// The cancel RPC hands back the refreshed status, so the dialog redraws
	// from one round trip; a failure stays inside the dialog next to the
	// button that caused it rather than as a global notice.
	async function cancelSubscription() {
		accountBusy = 'cancel';
		accountProblem = null;
		try {
			account = await rpc<AccountStatus>('cancel_subscription');
		} catch (err) {
			accountProblem = asRpcError(err);
		} finally {
			accountBusy = null;
		}
	}

	async function signOut() {
		accountBusy = 'signout';
		try {
			account = await rpc<AccountStatus>('sign_out');
		} catch (err) {
			notice = { title: 'Could not sign out', error: asRpcError(err) };
		} finally {
			accountBusy = null;
		}
	}

	async function requestSignInCode(email: string) {
		accountBusy = 'code';
		try {
			await rpc('request_sign_in_code', { email });
		} finally {
			accountBusy = null;
		}
	}

	async function verifySignInCode(email: string, code: string) {
		accountBusy = 'verify';
		try {
			account = await rpc<AccountStatus>('verify_sign_in_code', { email, code });
		} finally {
			accountBusy = null;
		}
	}

	async function loadHistory() {
		loadingHistory = true;
		try {
			history = await rpc<HistoryEntry[]>('list_history', { limit: 200 });
		} catch (err) {
			notice = { title: 'Something went wrong', error: asRpcError(err) };
		} finally {
			loadingHistory = false;
		}
	}

	async function clearHistory() {
		try {
			await rpc('clear_history', {});
			history = [];
		} catch (err) {
			notice = { title: 'Something went wrong', error: asRpcError(err) };
		}
	}

	/**
	 * Loads a past query into the editor without running it. Re-running an
	 * UPDATE or DROP because someone clicked a list item is not recoverable.
	 */
	function useHistory(entry: HistoryEntry) {
		if (active?.kind === 'query') {
			active.sql = entry.sql;
			return;
		}

		const tab = queryTab();
		tab.sql = entry.sql;
		tabs = [...tabs, tab];
		activeId = tab.id;
	}

	async function loadProfiles() {
		loadingProfiles = true;
		try {
			profiles = await rpc<Profile[]>('list_saved_connections');
		} catch (err) {
			notice = { title: 'Something went wrong', error: asRpcError(err) };
		} finally {
			loadingProfiles = false;
		}
	}

	function dsnProblem(value: string): string | null {
		const text = value.trim();
		if (!text) return 'A connection string is required.';

		// Anything the driver can route: postgres://… or the key=value form.
		if (!/:\/\//.test(text) && !text.includes('=')) {
			return 'That does not look like a connection string. Use postgres://user@host:5432/database, or host=… user=… dbname=…';
		}
		return null;
	}

	async function connect() {
		const problem = dsnProblem(dsn);
		if (problem) {
			notice = { title: 'Check the connection string', error: { code: 'invalid_dsn', message: problem } };
			return;
		}

		connecting = true;
		notice = null;
		try {
			session = await rpc<Session>('connect', { dsn, name: 'local' });
			await loadSchema();
			offerWorkTour();
		} catch (err) {
			notice = { title: 'Could not connect', error: asRpcError(err) };
		} finally {
			connecting = false;
		}
	}

	async function save() {
		const problem = dsnProblem(dsn);
		if (problem) {
			notice = { title: 'Check the connection string', error: { code: 'invalid_dsn', message: problem } };
			return;
		}

		saving = true;
		try {
			await rpc<Profile>('save_connection', { dsn, name: '' });
			await loadProfiles();
		} catch (err) {
			notice = { title: 'Could not save the connection', error: asRpcError(err) };
		} finally {
			saving = false;
		}
	}

	async function openProfile(profile: Profile) {
		openingId = profile.id;
		try {
			session = await rpc<Session>('open_saved_connection', { profileId: profile.id });
			await loadSchema();
			await loadProfiles();
			offerWorkTour();
		} catch (err) {
			notice = { title: 'Could not open the connection', error: asRpcError(err) };
		} finally {
			openingId = null;
		}
	}

	async function forgetProfile(profile: Profile) {
		try {
			await rpc('forget_saved_connection', { profileId: profile.id });
			await loadProfiles();
		} catch (err) {
			if (active) active.error = asRpcError(err);
		}
	}

	async function loadSchema() {
		if (!session) return;
		loadingSchema = true;
		try {
			schema = await rpc<Database>('introspect', { connectionId: session.id });
		} catch (err) {
			if (active) active.error = asRpcError(err);
		} finally {
			loadingSchema = false;
		}
	}

	async function disconnect() {
		if (!session) return;
		// Dropping the connection rolls back whatever is pending; make that a
		// choice rather than a surprise.
		if (
			txState === 'open' &&
			!(await ask('Uncommitted changes will be lost. Disconnect anyway?', {
				title: 'Discard changes?',
				kind: 'warning',
				okLabel: 'Disconnect',
				cancelLabel: 'Keep working'
			}))
		) {
			return;
		}
		try {
			await rpc('disconnect', { connectionId: session.id });
		} catch (err) {
			notice = { title: 'Something went wrong', error: asRpcError(err) };
		}
		session = null;
		schema = null;
		txState = 'none';

		// Table tabs are views of the database that just went away; query tabs
		// keep their SQL but drop results that no longer have a source.
		const kept = tabs.filter((t) => t.kind !== 'table');
		for (const tab of kept) {
			tab.result = null;
			tab.error = null;
		}
		tabs = kept.length ? kept : [queryTab()];
		if (!tabs.some((t) => t.id === activeId)) activeId = tabs[tabs.length - 1].id;
	}

	function selectTab(id: string) {
		activeId = id;
	}

	function newTab() {
		const tab = queryTab();
		tabs = [...tabs, tab];
		activeId = tab.id;
	}

	function closeTab(id: string) {
		const index = tabs.findIndex((t) => t.id === id);
		if (index === -1) return;

		const remaining = tabs.filter((t) => t.id !== id);
		tabs = remaining.length ? remaining : [queryTab()];

		if (activeId === id) {
			activeId = tabs[Math.min(index, tabs.length - 1)].id;
		}
	}

	function openTable(table: Table) {
		const wanted = tableKey(table);
		const existing = tabs.find((t) => t.kind === 'table' && refKey(t) === wanted);

		if (existing) {
			activeId = existing.id;
			if (!existing.result) loadPage(existing.id);
			return;
		}

		const created = tableTab(table, schema?.name ?? '');
		tabs = [...tabs, created];
		activeId = created.id;
		loadPage(created.id);
	}

	async function loadPage(id: string) {
		const tab = live(id);
		if (!session || !tab?.ref) return;

		tab.running = true;
		tab.error = null;

		tab.edits = {};

		try {
			tab.result = await rpc<ResultSet>('fetch_rows', {
				connectionId: session.id,
				schema: tab.ref.schema,
				table: tab.ref.table,
				limit: PAGE_SIZE,
				offset: tab.offset,
				sortBy: tab.sortBy ?? '',
				desc: tab.desc,
				filter: tab.filter
			});
		} catch (err) {
			tab.error = asRpcError(err);
			tab.result = null;
		} finally {
			tab.running = false;
		}
	}

	function goToPage(offset: number) {
		if (!active) return;
		active.offset = Math.max(0, offset);
		loadPage(active.id);
	}

	function sortBy(column: string) {
		if (!active || active.kind !== 'table') return;

		if (active.sortBy === column) {
			active.desc = !active.desc;
		} else {
			active.sortBy = column;
			active.desc = false;
		}
		// A different ordering makes the current offset meaningless — page 3 of
		// one ordering has no relationship to page 3 of another.
		active.offset = 0;
		loadPage(active.id);
	}

	async function runTab(id: string) {
		const tab = live(id);
		if (!session || !tab) return;

		tab.running = true;
		tab.error = null;
		tab.result = null;

		const pending = call<ResultSet>('execute', {
			connectionId: session.id,
			sql: tab.sql,
			readOnly: tab.readOnly,
			maxRows: Number(tab.maxRows) || 0,
			manualCommit
		});
		tab.inflightId = pending.id;

		try {
			tab.result = await pending.promise;
			txState = tab.result.txState ?? 'none';
		} catch (err) {
			tab.error = asRpcError(err);
			// An error inside an open transaction poisons it; ask rather than
			// guess, since the error envelope carries no transaction state.
			if (txState !== 'none') await settleTransaction('status');
		} finally {
			tab.running = false;
			tab.inflightId = null;
			loadHistory();
		}
	}

	async function settleTransaction(action: 'commit' | 'rollback' | 'status') {
		if (!session) return;
		try {
			const r = await rpc<{ txState: TxState }>('transaction', { connectionId: session.id, action });
			txState = r.txState;
		} catch (err) {
			notice = { title: action === 'commit' ? 'Could not commit' : 'Could not roll back', error: asRpcError(err) };
		}
	}

	// A row can only be addressed by its primary key, so a view or a
	// key-less table is browsable but not editable.
	let keyColumns = $derived.by(() => {
		if (!active || active.kind !== 'table' || !active.ref || !schema) return [];

		const table = schema.tables.find(
			(t) => t.schema === active.ref!.schema && t.name === active.ref!.table
		);
		if (!table || table.kind !== 'table') return [];

		return table.columns.filter((c) => c.isPrimaryKey).map((c) => c.name);
	});

	/**
	 * Filter columns come from the catalog, not from the last result. A failed
	 * query leaves no result, and sourcing columns from it would empty the
	 * filter editor at exactly the moment the filter needs correcting.
	 */
	let filterColumns = $derived.by(() => {
		if (!active || active.kind !== 'table' || !active.ref || !schema) return [];

		const table = schema.tables.find(
			(t) => t.schema === active.ref!.schema && t.name === active.ref!.table
		);
		if (!table) return [];

		return table.columns.map((c) => ({ name: c.name, dataType: c.dataType }));
	});

	let references = $derived.by(() => {
		if (!active || active.kind !== 'table' || !active.ref || !schema) return {};

		const table = schema.tables.find(
			(t) => t.schema === active.ref!.schema && t.name === active.ref!.table
		);
		if (!table) return {};

		const map: Record<string, { schema: string; table: string; column: string }> = {};
		for (const column of table.columns) {
			if (column.references) map[column.name] = column.references;
		}
		return map;
	});

	/**
	 * Opens the referenced table filtered to the one row this key points at.
	 * A fresh tab each time, because following two different keys into the
	 * same table are two different views of it.
	 */
	function followReference(column: string, value: unknown) {
		const target = references[column];
		if (!target || !schema) return;

		const table = schema.tables.find(
			(t) => t.schema === target.schema && t.name === target.table
		);
		if (!table) return;

		const filter: Filter[] = [{ column: target.column, op: 'eq', value }];
		const tab = tableTab(table, schema.name, filter);
		tab.title = `${target.table} · ${value}`;

		tabs = [...tabs, tab];
		activeId = tab.id;
		loadPage(tab.id);
	}

	/**
	 * Changing what is selected makes the current offset meaningless, so
	 * paging restarts — page 3 of one filter has no relationship to page 3
	 * of another.
	 */
	function applyFilters(filters: Filter[]) {
		if (!active) return;

		active.filter = filters;
		active.offset = 0;
		loadPage(active.id);
	}

	async function exportCsv() {
		const tab = active;
		if (!session || !tab) return;

		const suggested = tab.kind === 'table' ? `${tab.ref?.table ?? 'export'}.csv` : `${tab.title}.csv`;

		let path: string | null = null;
		if (usingFixtures) {
			path = `/tmp/${suggested}`;
		} else {
			path = await saveFileDialog({
				defaultPath: suggested,
				filters: [{ name: 'CSV', extensions: ['csv'] }]
			});
		}
		if (!path) return;

		tab.running = true;
		tab.error = null;

		try {
			const params: Record<string, unknown> = { connectionId: session.id, path };
			if (tab.kind === 'table' && tab.ref) {
				Object.assign(params, {
					schema: tab.ref.schema,
					table: tab.ref.table,
					sortBy: tab.sortBy ?? '',
					desc: tab.desc,
					filter: tab.filter
				});
			} else {
				params.sql = tab.sql;
			}

			exported = await rpc<{ path: string; rows: number }>('export_csv', params);
		} catch (err) {
			tab.error = asRpcError(err);
		} finally {
			tab.running = false;
		}
	}

	function editCell(row: number, column: string, value: string | null) {
		if (!active?.result) return;

		const original = active.result.rows[row]?.[active.result.columns.findIndex((c) => c.name === column)];
		const unchanged = value === null ? original === null : String(original ?? '') === value;

		const rowEdits = { ...(active.edits[row] ?? {}) };

		if (unchanged) delete rowEdits[column];
		else rowEdits[column] = value;

		const next = { ...active.edits };
		if (Object.keys(rowEdits).length === 0) delete next[row];
		else next[row] = rowEdits;

		active.edits = next;
	}

	function revertEdits() {
		if (active) active.edits = {};
	}

	async function saveEdits() {
		const tab = active;
		if (!session || !tab?.ref || !tab.result || keyColumns.length === 0) return;

		const columns = tab.result.columns;
		tab.saving = true;
		tab.error = null;

		// Sequential, stopping at the first failure. Anything already written
		// stays written and is dropped from the pending set, so Save can be
		// pressed again without repeating work.
		for (const rowIndex of Object.keys(tab.edits).map(Number).sort((a, b) => a - b)) {
			const set = tab.edits[rowIndex];
			const row = tab.result.rows[rowIndex];

			const key = keyColumns.map((name) => ({
				column: name,
				value: row[columns.findIndex((c) => c.name === name)]
			}));

			try {
				await rpc('update_row', {
					connectionId: session.id,
					schema: tab.ref.schema,
					table: tab.ref.table,
					key,
					set
				});
			} catch (err) {
				tab.error = asRpcError(err);
				tab.saving = false;
				return;
			}

			const remaining = { ...tab.edits };
			delete remaining[rowIndex];
			tab.edits = remaining;
		}

		tab.saving = false;
		loadPage(tab.id);
	}

	function run() {
		if (!active) return;
		if (active.kind === 'table') loadPage(active.id);
		else runTab(active.id);
	}

	async function cancel() {
		if (signInId) await rpc('cancel', { requestId: signInId });
		if (active?.inflightId) await rpc('cancel', { requestId: active.inflightId });
	}
</script>

<div class="shell" class:no-sidebar={!sidebarOpen}>
	{#if sidebarOpen}
	<Sidebar
		bind:dsn
		bind:width={sidebarWidth}
		{session}
		{schema}
		{profiles}
		{connecting}
		{saving}
		{loadingSchema}
		{loadingProfiles}
		{openingId}
		onconnect={connect}
		ondisconnect={disconnect}
		onsave={save}
		onopenprofile={openProfile}
		onforgetprofile={forgetProfile}
		onpicktable={openTable}
		{history}
		{loadingHistory}
		onpickhistory={useHistory}
		onclearhistory={clearHistory}
		filterTabId={active.id}
		{filterColumns}
		filters={active.filter}
		filterEnabled={active.kind === 'table'}
		onapplyfilters={applyFilters}
		{account}
		{accountBusy}
		onopensignin={() => (signInOpen = true)}
		onsignout={signOut}
		onopenupgrade={openUpgrade}
		onopenaccount={() => {
			accountOpen = true;
			accountProblem = null;
		}}
	/>
	{/if}

	<main>
		{#if !session}
			<!-- Nothing in the main pane means anything without a connection, so
			     none of it is shown. The drag region stays: with the tab bar gone
			     this is the only place left to grab the window. -->
			<div class="connect-first" data-tauri-drag-region>
				<span class="glyph"><Icon icon={PlugSocketIcon} size="28" /></span>
				<p class="headline">Connect to a database first</p>
				<p class="hint">
					Enter a connection string in the sidebar, or open a saved connection. Everything you do
					here stays on this machine.
				</p>
				{#if !sidebarOpen}
					<button class="btn" onclick={() => (sidebarOpen = true)}>
						<Icon icon={SidebarLeft01Icon} size="15" />
						Show sidebar
					</button>
				{/if}
			</div>
		{:else}
		<TabBar
			{tabs}
			{activeId}
			onselect={selectTab}
			onclose={closeTab}
			onnew={newTab}
			{sidebarOpen}
			ontogglesidebar={() => (sidebarOpen = !sidebarOpen)}
		/>

		<Toolbar
			bind:tab={active}
			connected={!!session}
			onrun={run}
			oncancel={cancel}
			onpage={goToPage}
			onsave={saveEdits}
			onrevert={revertEdits}
			onexport={exportCsv}
			oninsight={runInsight}
			{insightBusy}
			{aiReady}
			bind:manualCommit
			{txState}
			oncommit={() => settleTransaction('commit')}
			onrollback={() => settleTransaction('rollback')}
		/>

		<AskPanel
			connected={!!session}
			signedIn={account?.signedIn === true}
			samplesAllowed={['pro', 'team', 'enterprise'].includes(account?.entitlement?.tier ?? 'free')}
			tableName={askTable}
			onpreview={aiPreview}
			onrun={aiRun}
			onuse={useSql}
			onupgrade={openUpgrade}
		/>

		{#if active.kind === 'query'}
			<QueryEditor
				bind:sql={active.sql}
				bind:height={editorHeight}
				running={active.running}
				connected={!!session}
				onrun={run}
			/>
		{/if}

		<ResultGrid
			result={active.result}
			error={active.error}
			running={active.running}
			connected={!!session}
			sortBy={active.kind === 'table' ? active.sortBy : null}
			desc={active.desc}
			onsort={active.kind === 'table' ? sortBy : undefined}
			{keyColumns}
			edits={active.edits}
			onedit={active.kind === 'table' ? editCell : undefined}
			{references}
			onfollow={active.kind === 'table' ? followReference : undefined}
		/>

		<Insight
			{insight}
			running={insightBusy}
			error={insightError}
			title={insightTitle}
			ondismiss={() => {
				insight = null;
				insightError = null;
			}}
			onupgrade={openUpgrade}
		/>

		{#if exported}
			<div class="exported">
				Exported {exported.rows.toLocaleString()} rows to <code>{exported.path}</code>
				<button onclick={() => (exported = null)}>Dismiss</button>
			</div>
		{/if}

		<StatusRail
			result={active.result}
			error={active.error}
			running={active.running}
			connected={!!session}
		/>
		{/if}
	</main>
	<SignInDialog
		open={signInOpen}
		busy={accountBusy}
		onsignin={signIn}
		onrequestcode={requestSignInCode}
		onverifycode={verifySignInCode}
		onclose={() => (signInOpen = false)}
	/>

	<UpgradeDialog
		open={upgradeOpen}
		{plans}
		loading={plansLoading}
		currentTier={account?.entitlement?.tier ?? 'free'}
		busy={checkoutBusy}
		{checkout}
		problem={upgradeProblem}
		onchoose={startCheckout}
		onrefresh={loadAccount}
		onclose={closeUpgrade}
	/>

	<AccountDialog
		open={accountOpen}
		status={account}
		busy={accountBusy}
		problem={accountProblem}
		onupgrade={() => {
			accountOpen = false;
			openUpgrade();
		}}
		oncancel={cancelSubscription}
		onsignin={() => {
			accountOpen = false;
			signInOpen = true;
		}}
		onclose={() => (accountOpen = false)}
	/>

	<UpdateToast />

	{#if tour}
		{#key tour}<Tour part={tour} ondone={endTour} />{/key}
	{/if}

	<Notice {notice} ondismiss={() => (notice = null)} />
</div>

<style>
	.shell {
		display: flex;
		height: 100vh;
		overflow: hidden;
	}

	/* With the sidebar hidden there is nothing to hold the macOS traffic
	   lights, so the tab bar takes over the inset. Scoped to .tabbar: an
	   earlier version targeted .bar, which both the tab bar and the toolbar
	   used, and pushed the breadcrumb 72px off its own left edge. */
	.shell.no-sidebar :global(.tabbar) {
		padding-left: var(--titlebar-inset);
	}

	main {
		display: flex;
		flex-direction: column;
		flex: 1;
		min-width: 0;
	}

	.connect-first {
		display: flex;
		flex-direction: column;
		align-items: center;
		justify-content: center;
		gap: 4px;
		flex: 1;
		padding: 24px;
		padding-top: calc(24px + var(--titlebar-inset));
		text-align: center;
	}

	.connect-first .glyph {
		display: flex;
		align-items: center;
		justify-content: center;
		width: 52px;
		height: 52px;
		margin-bottom: 12px;
		color: var(--ink-dim);
		background: var(--raised);
		border-radius: 99px;
	}

	.connect-first .headline {
		margin: 0;
		font-size: 15px;
		font-weight: 600;
		letter-spacing: -0.01em;
		color: var(--ink-bright);
	}

	.connect-first .hint {
		max-width: 42ch;
		margin: 0;
		font-size: 12.5px;
		line-height: 1.6;
		color: var(--ink-dim);
	}

	.connect-first .btn {
		margin-top: 18px;
	}

	.exported {
		display: flex;
		align-items: center;
		gap: 12px;
		flex: none;
		margin: 0 12px 8px;
		padding: 8px 12px;
		font-size: 12px;
		color: var(--ink);
		background: color-mix(in srgb, var(--live) 8%, var(--panel));
		border: 1px solid color-mix(in srgb, var(--live) 30%, transparent);
		border-radius: var(--radius);
	}

	.exported code {
		font-family: var(--mono);
		color: var(--ink-dim);
		overflow: hidden;
		text-overflow: ellipsis;
		white-space: nowrap;
	}

	.exported button {
		margin-left: auto;
		flex: none;
		padding: 3px 8px;
		font-size: 11.5px;
		font-weight: 500;
		color: var(--ink-dim);
		border-radius: var(--radius-sm);
	}

	.exported button:hover {
		color: var(--ink-bright);
		background: var(--raised);
	}

	@media (max-width: 720px) {
		.shell {
			flex-direction: column;
		}
	}
</style>
