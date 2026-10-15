<script lang="ts">
	import Icon from './Icon.svelte';
	import {
		Database01Icon,
		PlugSocketIcon,
		Unlink02Icon,
		BookmarkCheck01Icon,
	} from '@hugeicons/core-free-icons';
	import AccountPanel from './AccountPanel.svelte';
	import Mark from './Mark.svelte';
	import FilterPanel from './FilterPanel.svelte';
	import HistoryPanel from './HistoryPanel.svelte';
	import SavedConnections from './SavedConnections.svelte';
	import SchemaTree from './SchemaTree.svelte';
	import type {
		AccountStatus,
		Database,
		Filter,
		HistoryEntry,
		Profile,
		ResultColumn,
		Session,
		Table
	} from '$lib/rpc';

	let {
		dsn = $bindable(),
		session,
		schema,
		profiles,
		connecting,
		saving,
		loadingSchema,
		loadingProfiles,
		openingId,
		onconnect,
		ondisconnect,
		onsave,
		onopenprofile,
		onforgetprofile,
		onpicktable,
		history,
		loadingHistory,
		onpickhistory,
		onclearhistory,
		filterTabId,
		filterColumns,
		filters,
		filterEnabled,
		onapplyfilters,
		account,
		accountBusy,
		onopensignin,
		onsignout,
		onopenupgrade,
		onopenaccount,
		width = $bindable()
	}: {
		dsn: string;
		session: Session | null;
		schema: Database | null;
		profiles: Profile[];
		connecting: boolean;
		saving: boolean;
		loadingSchema: boolean;
		loadingProfiles: boolean;
		openingId: string | null;
		onconnect: () => void;
		ondisconnect: () => void;
		onsave: () => void;
		onopenprofile: (profile: Profile) => void;
		onforgetprofile: (profile: Profile) => void;
		onpicktable: (table: Table) => void;
		history: HistoryEntry[];
		loadingHistory: boolean;
		onpickhistory: (entry: HistoryEntry) => void;
		onclearhistory: () => void;
		filterTabId: string;
		filterColumns: ResultColumn[];
		filters: Filter[];
		filterEnabled: boolean;
		onapplyfilters: (filters: Filter[]) => void;
		account: AccountStatus | null;
		accountBusy: string | null;
		onopensignin: () => void;
		onsignout: () => void;
		onopenupgrade: () => void;
		onopenaccount: () => void;
		width: number;
	} = $props();

	const MIN = 200;
	const MAX = 560;

	let dragging = $state(false);

	function startResize(event: PointerEvent) {
		event.preventDefault();
		dragging = true;
		(event.target as HTMLElement).setPointerCapture(event.pointerId);
	}

	$effect(() => {
		document.body.classList.toggle('resizing', dragging);
		return () => document.body.classList.remove('resizing');
	});

	function resize(event: PointerEvent) {
		if (!dragging) return;
		width = Math.min(MAX, Math.max(MIN, event.clientX));
	}

	function endResize(event: PointerEvent) {
		dragging = false;
		(event.target as HTMLElement).releasePointerCapture(event.pointerId);
	}

	function target(url: string): string {
		return url.replace(/^[a-z]+:\/\//i, '').replace(/\?.*$/, '');
	}
</script>

<aside style:width="{width}px">
	<div class="brand" data-tauri-drag-region>
		<Mark size={20} />
		<span class="word">QueryFlow Studio</span>
	</div>

	<div class="connection">
		{#if session}
			<div class="live">
				<span class="badge"><Icon icon={Database01Icon} size="var(--icon-sm)" /></span>
				<div class="who">
					<span class="host" title={target(dsn)}>{target(dsn)}</span>
					{#if schema?.version}
						<span class="engine">PostgreSQL {schema.version.split(' ')[0]}</span>
					{/if}
				</div>
				<button class="icon-btn" onclick={ondisconnect} title="Disconnect" aria-label="Disconnect">
					<Icon icon={Unlink02Icon} size="16" />
				</button>
			</div>
		{:else}
			<input
				class="input"
				data-tour="dsn"
				bind:value={dsn}
				spellcheck="false"
				autocomplete="off"
				placeholder="postgres://user@host:5432/database"
				title="Also accepts host=… user=… dbname=… form"
				onkeydown={(e) => e.key === 'Enter' && onconnect()}
			/>
			<div class="actions">
				<button class="btn primary" data-tour="connect" onclick={onconnect} disabled={connecting || !dsn.trim()}>
					<Icon icon={PlugSocketIcon} size="var(--icon-sm)" />
					{connecting ? 'Connecting' : 'Connect'}
				</button>
				<button class="btn" data-tour="save" onclick={onsave} disabled={saving || !dsn.trim()} title="Save this connection">
					<Icon icon={BookmarkCheck01Icon} size="var(--icon-sm)" />
					{saving ? 'Saving' : 'Save'}
				</button>
			</div>
		{/if}
	</div>

	<div class="stack">
		{#if session}
			<SchemaTree {schema} loading={loadingSchema} onpick={onpicktable} />
		{:else}
			<SavedConnections
				{profiles}
				loading={loadingProfiles}
				busyId={openingId}
				onopen={onopenprofile}
				onforget={onforgetprofile}
			/>
		{/if}

		{#if session}
			<FilterPanel
				tabId={filterTabId}
				columns={filterColumns}
				{filters}
				enabled={filterEnabled}
				onapply={onapplyfilters}
			/>
		{/if}

		<HistoryPanel
			entries={history}
			loading={loadingHistory}
			onpick={onpickhistory}
			onclear={onclearhistory}
		/>
	</div>

	<AccountPanel status={account} busy={accountBusy} onopen={onopensignin} {onsignout} onupgrade={onopenupgrade} onmanage={onopenaccount} />
	<!-- svelte-ignore a11y_no_static_element_interactions -->
	<div
		class="grip"
		class:dragging
		onpointerdown={startResize}
		onpointermove={resize}
		onpointerup={endResize}
		ondblclick={() => (width = 278)}
		title="Drag to resize · double-click to reset"
	></div>
</aside>

<style>
	aside {
		position: relative;
		display: flex;
		flex-direction: column;
		flex: none;
		background: var(--panel);
		border-right: 1px solid var(--rule);
		overflow: hidden;
	}

	.brand {
		display: flex;
		align-items: center;
		gap: 9px;
		height: var(--rail);
		flex: none;
		padding: 0 14px 0 calc(14px + var(--titlebar-inset));
		border-bottom: 1px solid var(--rule);
	}

	/* Tauri only starts a drag when the mousedown lands on the drag-region
	   element itself, so the logo and name must not swallow the event. */
	.brand > :global(*) {
		pointer-events: none;
	}

	.word {
		min-width: 0;
		overflow: hidden;
		text-overflow: ellipsis;
		white-space: nowrap;
		font-size: 14px;
		font-weight: 700;
		letter-spacing: -0.01em;
		color: var(--ink-bright);
	}

	.connection {
		flex: none;
		padding: 12px 14px;
		border-bottom: 1px solid var(--rule);
	}

	.connection input {
		width: 100%;
		font-family: var(--mono);
		font-size: 12px;
	}

	.actions {
		display: flex;
		gap: 8px;
		margin-top: 8px;
	}

	.primary {
		flex: 1;
	}

	.live {
		display: flex;
		align-items: center;
		gap: 9px;
	}

	.badge {
		display: flex;
		align-items: center;
		justify-content: center;
		flex: none;
		width: 26px;
		height: 26px;
		color: var(--live);
		background: color-mix(in srgb, var(--live) 12%, transparent);
		border-radius: 99px;
	}

	.icon-btn {
		display: flex;
		align-items: center;
		justify-content: center;
		flex: none;
		width: 26px;
		height: 26px;
		padding: 0;
		color: var(--ink-faint);
		border-radius: var(--radius-sm);
	}

	.icon-btn:hover {
		color: var(--alert);
		background: color-mix(in srgb, var(--alert) 12%, transparent);
	}

	.who {
		display: flex;
		flex-direction: column;
		min-width: 0;
		flex: 1;
	}

	.host {
		font-family: var(--mono);
		font-size: 12px;
		color: var(--ink);
		overflow: hidden;
		text-overflow: ellipsis;
		white-space: nowrap;
	}

	.engine {
		font-size: 11px;
		color: var(--ink-faint);
		overflow: hidden;
		text-overflow: ellipsis;
		white-space: nowrap;
	}

	.stack {
		display: flex;
		flex-direction: column;
		flex: 1;
		min-height: 0;
	}

	.grip {
		position: absolute;
		inset: 0 -3px 0 auto;
		width: 6px;
		cursor: col-resize;
		z-index: 2;
	}

	.grip:hover,
	.grip.dragging {
		background: color-mix(in srgb, var(--live) 45%, transparent);
	}
</style>
