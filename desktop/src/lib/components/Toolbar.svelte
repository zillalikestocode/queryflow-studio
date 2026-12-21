<script lang="ts">
	import Icon from './Icon.svelte';
	import PlayIcon from 'phosphor-svelte/lib/PlayIcon';
	import StopIcon from 'phosphor-svelte/lib/StopIcon';
	import DownloadSimpleIcon from 'phosphor-svelte/lib/DownloadSimpleIcon';
	import ArrowClockwiseIcon from 'phosphor-svelte/lib/ArrowClockwiseIcon';
	import SparkleIcon from 'phosphor-svelte/lib/SparkleIcon';
	import CaretDoubleLeftIcon from 'phosphor-svelte/lib/CaretDoubleLeftIcon';
	import CaretLeftIcon from 'phosphor-svelte/lib/CaretLeftIcon';
	import CaretRightIcon from 'phosphor-svelte/lib/CaretRightIcon';
	import FloppyDiskIcon from 'phosphor-svelte/lib/FloppyDiskIcon';
	import ArrowUUpLeftIcon from 'phosphor-svelte/lib/ArrowUUpLeftIcon';
	import CheckCircleIcon from 'phosphor-svelte/lib/CheckCircleIcon';
	import FunnelIcon from 'phosphor-svelte/lib/FunnelIcon';
	import LockIcon from 'phosphor-svelte/lib/LockIcon';
	import LockOpenIcon from 'phosphor-svelte/lib/LockOpenIcon';
	import GitCommitIcon from 'phosphor-svelte/lib/GitCommitIcon';
	import { compactCount, pageRange } from '$lib/format';
	import { summarise } from '$lib/filters';
	import type { Tab } from '$lib/tabs';
	import type { TxState } from '$lib/rpc';

	let {
		tab = $bindable(),
		connected,
		onrun,
		oncancel,
		onpage,
		onsave,
		onrevert,
		onexport,
		oninsight,
		insightBusy,
		aiReady,
		manualCommit = $bindable(),
		txState,
		oncommit,
		onrollback
	}: {
		tab: Tab;
		connected: boolean;
		onrun: () => void;
		oncancel: () => void;
		onpage: (offset: number) => void;
		onsave: () => void;
		onrevert: () => void;
		onexport: () => void;
		oninsight: () => void;
		insightBusy: boolean;
		aiReady: boolean;
		manualCommit: boolean;
		txState: TxState;
		oncommit: () => void;
		onrollback: () => void;
	} = $props();

	let dirtyRows = $derived(Object.keys(tab.edits).length);

	const PAGE = 100;

	let shown = $derived(tab.result?.rows.length ?? 0);
	let hasPrev = $derived(tab.offset > 0);
	let hasNext = $derived(tab.result?.truncated ?? false);
	let page = $derived(Math.floor(tab.offset / PAGE) + 1);

	// Only an estimate, and meaningless once a filter narrows the set — so it
	// is shown as approximate, or not at all.
	let estimatedPages = $derived(
		tab.filter.length === 0 && tab.estimated >= 0 ? Math.max(1, Math.ceil(tab.estimated / PAGE)) : 0
	);

	function goToPage(raw: string) {
		const wanted = Number(raw);
		if (!Number.isFinite(wanted) || wanted < 1) return;
		onpage((Math.floor(wanted) - 1) * PAGE);
	}
</script>

<div class="bar">
	{#if tab.kind === 'table'}
		<nav class="crumbs">
			{#each tab.source as part, i (i)}
				{#if i > 0}<span class="sep">/</span>{/if}
				<span class:last={i === tab.source.length - 1}>{part}</span>
			{/each}
		</nav>
	{:else}
		<!-- The tab already names the query; what this side can say instead is
		     how it will run. Modes are pressed chips, not checkboxes: a toolbar
		     holds states you toggle, and a form holds fields you fill. -->
		<div class="modes">
			<button
				class="mode"
				aria-pressed={tab.readOnly}
				onclick={() => (tab.readOnly = !tab.readOnly)}
				title="Refuse statements that write"
			>
				<Icon icon={tab.readOnly ? LockIcon : LockOpenIcon} size="13" />
				Read only
			</button>
			<button
				class="mode"
				aria-pressed={manualCommit}
				disabled={txState !== 'none'}
				onclick={() => (manualCommit = !manualCommit)}
				title="Hold changes in a transaction until you commit or roll back"
			>
				<Icon icon={GitCommitIcon} size="13" />
				Manual commit
			</button>
			<label class="mode limit" title="Stop after this many rows">
				<span>Limit</span>
				<input class="num" type="number" min="1" bind:value={tab.maxRows} />
			</label>
		</div>
	{/if}

	<div class="controls">
		{#if dirtyRows > 0}
			<span class="dirty">{dirtyRows} {dirtyRows === 1 ? 'row' : 'rows'} changed</span>
			<button class="save" onclick={onsave} disabled={tab.saving}>
				<Icon icon={FloppyDiskIcon} size="var(--icon-sm)" />
				{tab.saving ? 'Saving' : 'Save'}
			</button>
			<button onclick={onrevert} disabled={tab.saving}>
				<Icon icon={ArrowUUpLeftIcon} size="var(--icon-sm)" />
				Revert
			</button>
		{/if}

		{#if tab.kind === 'table'}
			<div class="range">
				<span class="shown">{pageRange(tab.offset, shown)}</span>
				{#if tab.filter.length > 0}
					<span class="filtered" title={summarise(tab.filter)}>
						<Icon icon={FunnelIcon} size="12" />
						{tab.filter.length}
					</span>
				{:else if tab.estimated >= 0}
					<span class="of">of ~{compactCount(tab.estimated)}</span>
				{/if}
			</div>

			<div class="pager">
				<span class="of">Page</span>
				<input
					class="page"
					type="number"
					min="1"
					value={page}
					onkeydown={(e) => {
						if (e.key === 'Enter') e.currentTarget.blur();
					}}
					onblur={(e) => goToPage(e.currentTarget.value)}
				/>
				{#if estimatedPages > 0}
					<span class="of">/ ~{estimatedPages.toLocaleString()}</span>
				{/if}
			</div>

			<button
				class="step"
				onclick={() => onpage(0)}
				disabled={!hasPrev || tab.running}
				title="First page"><Icon icon={CaretDoubleLeftIcon} size="14" /></button
			>
			<button
				class="step"
				onclick={() => onpage(tab.offset - 100)}
				disabled={!hasPrev || tab.running}
				title="Previous page"><Icon icon={CaretLeftIcon} size="14" /></button
			>
			<button
				class="step"
				onclick={() => onpage(tab.offset + 100)}
				disabled={!hasNext || tab.running}
				title="Next page"><Icon icon={CaretRightIcon} size="14" /></button
			>
			<button onclick={onrun} disabled={!connected || tab.running}>
				<Icon icon={ArrowClockwiseIcon} size="var(--icon-sm)" />
				{tab.running ? 'Loading' : 'Refresh'}
			</button>
			<button onclick={onexport} disabled={!connected || tab.running}>
				<Icon icon={DownloadSimpleIcon} size="var(--icon-sm)" />
				Export
			</button>
			<button class="ai" onclick={oninsight} disabled={!aiReady || insightBusy} title="Describe this table">
				<Icon icon={SparkleIcon} size="var(--icon-sm)" />
				{insightBusy ? 'Reading' : 'Describe'}
			</button>
		{:else}
			{#if txState !== 'none'}
				<span class="tx" class:failed={txState === 'failed'}>
					{txState === 'failed' ? 'Transaction failed — roll back to continue' : 'Uncommitted changes'}
				</span>
				{#if txState === 'open'}
					<button class="commit" onclick={oncommit} disabled={tab.running}>
						<Icon icon={CheckCircleIcon} size="var(--icon-sm)" />
						Commit
					</button>
				{/if}
				<button class="rollback" onclick={onrollback} disabled={tab.running}>
					<Icon icon={ArrowUUpLeftIcon} size="var(--icon-sm)" />
					Roll back
				</button>
				<span class="gap"></span>
			{/if}

			<button class="ai" data-tour="insight" onclick={oninsight} disabled={!aiReady || insightBusy || !tab.sql.trim()} title="Explain this query">
				<Icon icon={SparkleIcon} size="var(--icon-sm)" />
				{insightBusy ? 'Reading' : 'Explain'}
			</button>
			<button data-tour="export" onclick={onexport} disabled={!connected || tab.running || !tab.result}>
				<Icon icon={DownloadSimpleIcon} size="var(--icon-sm)" />
				Export
			</button>

			<!-- One slot: Run while idle, Cancel while running. A Cancel that
			     is disabled most of the day is a control with nothing to do. -->
			{#if tab.running}
				<button class="cancel" onclick={oncancel}>
					<Icon icon={StopIcon} size="var(--icon-sm)" />
					Cancel
				</button>
			{:else}
				<button class="run" data-tour="run" onclick={onrun} disabled={!connected}>
					<Icon icon={PlayIcon} size="var(--icon-sm)" />
					Run
					<span class="chord">⌘↵</span>
				</button>
			{/if}
		{/if}
	</div>
</div>

<style>
	.bar {
		display: flex;
		align-items: center;
		flex-wrap: wrap;
		gap: 4px 8px;
		min-height: 38px;
		flex: none;
		padding: 5px 8px 5px 0;
		background: var(--panel);
		border-bottom: 1px solid var(--rule);
	}

	/* The basis, not the text, decides when the bar wraps, so a long table
	   name truncates before it pushes the controls to a second line. */
	.crumbs {
		flex: 1 1 120px;
		display: flex;
		align-items: center;
		gap: 8px;
		min-width: 0;
		padding-left: 16px;
		font-family: var(--mono);
		font-size: 12px;
		color: var(--ink-faint);
		overflow: hidden;
		white-space: nowrap;
	}

	.crumbs .last {
		color: var(--ink-bright);
	}

	.sep {
		color: var(--rule-strong);
	}

	/* Controls are gapped chips rather than a run of border-left cells, so
	   the bar reads as a set of actions instead of a table header. */
	.controls {
		display: flex;
		align-items: center;
		justify-content: flex-end;
		flex-wrap: wrap;
		gap: 4px;
		margin-left: auto;
	}

	.range,
	.pager,
	.dirty {
		display: flex;
		align-items: center;
		gap: 7px;
		height: 26px;
		padding: 0 8px;
		font-family: var(--mono);
		font-size: 12px;
		white-space: nowrap;
	}

	.shown {
		color: var(--ink);
		font-variant-numeric: tabular-nums;
	}

	.filtered {
		display: flex;
		align-items: center;
		gap: 5px;
		color: var(--live);
	}

	.page {
		width: 52px;
		height: 24px;
		padding: 0 6px;
		font-family: var(--mono);
		font-size: 12px;
		text-align: right;
		color: var(--ink);
		background: var(--base);
		border: 1px solid var(--rule);
		border-radius: var(--radius-sm);
		font-variant-numeric: tabular-nums;
	}

	.page:focus {
		outline: none;
		border-color: color-mix(in srgb, var(--live) 60%, transparent);
	}

	.page::-webkit-inner-spin-button {
		appearance: none;
	}

	.dirty {
		font-family: var(--sans);
		color: var(--live);
	}

	.of {
		color: var(--ink-faint);
	}

	.modes {
		display: flex;
		align-items: center;
		gap: 4px;
		min-width: 0;
		padding-left: 10px;
	}

	/* Off: quiet outline. On: the same live tint the Run chip uses, so "this
	   is in effect" and "this will act" share one visual meaning of green. */
	.mode {
		display: flex;
		align-items: center;
		gap: 6px;
		height: 26px;
		padding: 0 9px;
		font-size: 12px;
		font-weight: 500;
		white-space: nowrap;
		color: var(--ink-faint);
		border: 1px solid var(--rule);
		border-radius: 99px;
		transition: color var(--tick), background var(--tick), border-color var(--tick), transform 160ms var(--ease-out);
	}

	.mode:hover:not(:disabled) {
		color: var(--ink);
		border-color: var(--rule-strong);
	}

	.mode[aria-pressed='true'] {
		color: var(--live);
		background: color-mix(in srgb, var(--live) 10%, transparent);
		border-color: color-mix(in srgb, var(--live) 35%, transparent);
	}

	.mode:disabled {
		opacity: 0.55;
		cursor: default;
	}

	.limit {
		gap: 5px;
		padding-right: 4px;
		color: var(--ink-faint);
		cursor: text;
	}

	.limit .num {
		width: 52px;
		height: 20px;
		padding: 0 6px;
		font-family: var(--mono);
		font-size: 12px;
		text-align: right;
		color: var(--ink);
		background: transparent;
		border: 0;
		border-radius: 99px;
		font-variant-numeric: tabular-nums;
	}

	.limit:focus-within {
		color: var(--ink);
		border-color: color-mix(in srgb, var(--live) 60%, transparent);
	}

	.limit .num:focus {
		outline: none;
	}

	.limit .num::-webkit-inner-spin-button {
		appearance: none;
	}

	.gap {
		width: 6px;
	}

	button {
		display: flex;
		align-items: center;
		gap: 6px;
		height: 26px;
		padding: 0 9px;
		font-size: 12px;
		font-weight: 500;
		white-space: nowrap;
		color: var(--ink-dim);
		border-radius: var(--radius-sm);
		transition: color var(--tick), background var(--tick), transform 160ms var(--ease-out);
	}

	button:active:not(:disabled) {
		transform: scale(0.97);
	}

	button:hover:not(:disabled) {
		color: var(--ink-bright);
		background: var(--raised);
	}

	button.step {
		width: 26px;
		padding: 0;
		justify-content: center;
	}

	button.ai:hover:not(:disabled) {
		color: var(--live);
	}

	/* The one action per tab that does something is the one filled chip. */
	button.run,
	button.save {
		color: var(--live);
		background: color-mix(in srgb, var(--live) 10%, transparent);
	}

	button.run:hover:not(:disabled),
	button.save:hover:not(:disabled) {
		color: var(--live);
		background: color-mix(in srgb, var(--live) 18%, transparent);
	}

	button:disabled {
		color: var(--ink-faint);
		background: transparent;
		cursor: default;
	}

	/* Cancel takes Run's slot and its fill, in the colour of stopping. */
	button.cancel {
		color: var(--alert);
		background: color-mix(in srgb, var(--alert) 10%, transparent);
	}

	button.cancel:hover:not(:disabled) {
		color: var(--alert);
		background: color-mix(in srgb, var(--alert) 18%, transparent);
	}

	/* Pending work is the one state the user must not lose track of, so it
	   gets amber, the app's colour for "attention, not error". */
	.tx {
		font-size: 11.5px;
		color: var(--caution);
		white-space: nowrap;
	}

	.tx.failed {
		color: var(--alert);
	}

	button.commit {
		color: var(--live);
		background: color-mix(in srgb, var(--live) 10%, transparent);
	}

	button.commit:hover:not(:disabled) {
		color: var(--live);
		background: color-mix(in srgb, var(--live) 18%, transparent);
	}

	button.rollback:hover:not(:disabled) {
		color: var(--alert);
		background: color-mix(in srgb, var(--alert) 12%, transparent);
	}

	.chord {
		font-family: var(--mono);
		font-size: 11px;
		color: color-mix(in srgb, var(--live) 60%, transparent);
	}
</style>
