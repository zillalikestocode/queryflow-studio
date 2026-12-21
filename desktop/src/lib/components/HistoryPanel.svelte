<script lang="ts">
	import Icon from './Icon.svelte';
	import CaretDownIcon from 'phosphor-svelte/lib/CaretDownIcon';
	import CaretRightIcon from 'phosphor-svelte/lib/CaretRightIcon';
	import ClockCounterClockwiseIcon from 'phosphor-svelte/lib/ClockCounterClockwiseIcon';
	import TrashIcon from 'phosphor-svelte/lib/TrashIcon';
	import WarningIcon from 'phosphor-svelte/lib/WarningIcon';
	import CheckIcon from 'phosphor-svelte/lib/CheckIcon';
	import { duration, rowCount } from '$lib/format';
	import type { HistoryEntry } from '$lib/rpc';

	let {
		entries,
		loading,
		onpick,
		onclear
	}: {
		entries: HistoryEntry[];
		loading: boolean;
		onpick: (entry: HistoryEntry) => void;
		onclear: () => void;
	} = $props();

	let open = $state(true);
	let filter = $state('');

	let matches = $derived.by(() => {
		const needle = filter.trim().toLowerCase();
		if (!needle) return entries;
		return entries.filter((e) => e.sql.toLowerCase().includes(needle));
	});

	let groups = $derived.by(() => {
		const buckets = new Map<string, HistoryEntry[]>();
		for (const entry of matches) {
			const day = dayOf(entry.startedAt);
			buckets.set(day, [...(buckets.get(day) ?? []), entry]);
		}
		return [...buckets.entries()];
	});

	function dayOf(iso: string): string {
		const when = new Date(iso);
		const today = new Date();
		const yesterday = new Date(today);
		yesterday.setDate(today.getDate() - 1);

		if (when.toDateString() === today.toDateString()) return 'Today';
		if (when.toDateString() === yesterday.toDateString()) return 'Yesterday';
		return when.toLocaleDateString(undefined, { day: 'numeric', month: 'short' });
	}

	function clockOf(iso: string): string {
		return new Date(iso).toLocaleTimeString(undefined, { hour: '2-digit', minute: '2-digit' });
	}

	function outcome(entry: HistoryEntry): string {
		if (entry.errorCode) return entry.errorCode;
		if (entry.rowsAffected >= 0) return `${entry.rowsAffected.toLocaleString()} affected`;
		if (entry.rowCount >= 0) return rowCount(entry.rowCount);
		return '';
	}

	function preview(sql: string): string {
		return sql.replace(/\s+/g, ' ').trim();
	}
</script>

<section class="panel" class:collapsed={!open}>
	<div class="head">
		<button class="toggle" onclick={() => (open = !open)}>
			<Icon icon={open ? CaretDownIcon : CaretRightIcon} size="14" class="chev" />
			<Icon icon={ClockCounterClockwiseIcon} size="var(--icon-sm)" />
			<span class="eyebrow">History</span>
		</button>
		{#if open && entries.length > 0}
			<button class="clear" onclick={onclear} title="Clear history" aria-label="Clear history">
					<Icon icon={TrashIcon} size="13" />
				</button>
		{/if}
	</div>

	{#if open}
		{#if entries.length > 4}
			<div class="search">
				<input bind:value={filter} spellcheck="false" placeholder="Search queries" />
			</div>
		{/if}

		<div class="body">
			{#if loading}
				<p class="note">Reading history…</p>
			{:else if entries.length === 0}
				<p class="note">Queries you run are kept here, on this machine only.</p>
			{:else if matches.length === 0}
				<p class="note">Nothing matches “{filter}”.</p>
			{:else}
				{#each groups as [day, list] (day)}
					<div class="day">{day}</div>
					{#each list as entry (entry.id)}
						<button
							class="entry"
							class:failed={!!entry.errorCode}
							onclick={() => onpick(entry)}
							title={entry.sql}
						>
							<span class="sql">{preview(entry.sql)}</span>
							<span class="meta">
								<Icon icon={entry.errorCode ? WarningIcon : CheckIcon} size="11" class="verdict" />
								<span class="clock">{clockOf(entry.startedAt)}</span>
								<span class="outcome">{outcome(entry)}</span>
								<span class="took">{duration(entry.durationMs)}</span>
							</span>
						</button>
					{/each}
				{/each}
			{/if}
		</div>
	{/if}
</section>

<style>
	.panel {
		display: flex;
		flex-direction: column;
		/* The panel that gives way when the sidebar is short: it scrolls, and
		   its header alone (32px) is still enough to use it. */
		flex: 0 1 auto;
		max-height: 44%;
		min-height: 32px;
		border-top: 1px solid var(--rule);
		overflow: hidden;
	}

	.panel.collapsed {
		max-height: none;
	}

	.head {
		display: flex;
		align-items: center;
		justify-content: space-between;
		gap: 8px;
		height: 32px;
		flex: none;
		padding-right: 12px;
		border-bottom: 1px solid var(--rule);
	}

	.toggle {
		display: flex;
		align-items: center;
		gap: 8px;
		height: 100%;
		flex: 1;
		min-width: 0;
		padding: 0 12px 0 11px;
		color: var(--ink-dim);
		transition: color var(--tick);
	}

	.toggle:hover {
		color: var(--ink-bright);
	}

	.toggle :global(svg.chev) {
		color: var(--ink-faint);
	}

	.clear {
		display: flex;
		align-items: center;
		justify-content: center;
		width: 24px;
		height: 24px;
		color: var(--ink-faint);
		border-radius: var(--radius-sm);
	}

	.clear:hover {
		color: var(--alert);
		background: color-mix(in srgb, var(--alert) 12%, transparent);
	}

	.search {
		flex: none;
		border-bottom: 1px solid var(--rule-soft);
	}

	.search input {
		width: 100%;
		height: 28px;
		padding: 0 14px;
		font-size: 12px;
	}

	.search input::placeholder {
		color: var(--ink-faint);
	}

	.body {
		flex: 1;
		min-height: 0;
		overflow-y: auto;
	}

	.note {
		margin: 0;
		padding: 12px 14px;
		font-size: 12px;
		line-height: 1.6;
		color: var(--ink-faint);
	}

	.day {
		overflow: hidden;
		text-overflow: ellipsis;
		white-space: nowrap;
		padding: 12px 14px 4px;
		font-size: 11.5px;
		font-weight: 500;
		color: var(--ink-faint);
	}

	.entry {
		display: block;
		padding: 6px 8px 7px;
		text-align: left;
		margin: 0 6px;
		width: calc(100% - 12px);
		border-radius: var(--radius-sm);
		transition: background var(--tick);
	}

	.entry:hover {
		background: var(--raised);
	}

	.sql {
		display: block;
		font-family: var(--mono);
		font-size: 12px;
		color: var(--ink);
		white-space: nowrap;
		overflow: hidden;
		text-overflow: ellipsis;
	}

	.entry.failed .sql {
		color: var(--ink-dim);
	}

	.meta {
		display: flex;
		gap: 10px;
		min-width: 0;
		margin-top: 2px;
		font-size: 11px;
		color: var(--ink-faint);
	}

	.clock {
		flex: none;
		font-variant-numeric: tabular-nums;
	}

	.outcome {
		min-width: 0;
		overflow: hidden;
		text-overflow: ellipsis;
		white-space: nowrap;
	}

	.entry.failed .outcome {
		color: var(--alert);
	}

	.entry :global(svg.verdict) {
		color: color-mix(in srgb, var(--live) 70%, transparent);
	}

	.entry.failed :global(svg.verdict) {
		color: var(--alert);
	}

	.took {
		flex: none;
		margin-left: auto;
		font-variant-numeric: tabular-nums;
	}
</style>
