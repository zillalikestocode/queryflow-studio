<script lang="ts">
	import Icon from './Icon.svelte';
	import PlugsIcon from 'phosphor-svelte/lib/PlugsIcon';
	import PlayIcon from 'phosphor-svelte/lib/PlayIcon';
	import TrayIcon from 'phosphor-svelte/lib/TrayIcon';
	import CircleNotchIcon from 'phosphor-svelte/lib/CircleNotchIcon';
	import CheckCircleIcon from 'phosphor-svelte/lib/CheckCircleIcon';
	import CaretDownIcon from 'phosphor-svelte/lib/CaretDownIcon';
	import CaretUpIcon from 'phosphor-svelte/lib/CaretUpIcon';
	import { cellClass, glyphOf, renderCell } from '$lib/datatype';
	import type { ResultSet, RpcError } from '$lib/rpc';

	let {
		result,
		error,
		running,
		connected,
		sortBy = null,
		desc = false,
		onsort,
		keyColumns = [],
		edits = {},
		onedit,
		references = {},
		onfollow,
	}: {
		result: ResultSet | null;
		error: RpcError | null;
		running: boolean;
		connected: boolean;
		sortBy?: string | null;
		desc?: boolean;
		onsort?: (column: string) => void;
		keyColumns?: string[];
		edits?: Record<number, Record<string, string | null>>;
		onedit?: (row: number, column: string, value: string | null) => void;
		references?: Record<string, { schema: string; table: string; column: string }>;
		onfollow?: (column: string, value: unknown) => void;
	} = $props();

	let editing = $state<{ row: number; column: string } | null>(null);
	let draft = $state('');

	// Without a primary key no single row can be addressed, so the grid is
	// read-only rather than pretending an edit could be saved.
	let editable = $derived(!!onedit && keyColumns.length > 0);

	// Rows are added as the grid is scrolled: 1,000 rows of a wide table is
	// tens of thousands of cells, and building them all at once stalls the app.
	// ponytail: rows stay once added; recycle them if deep scrolling gets heavy.
	const CHUNK = 200;
	let visible = $state(CHUNK);

	$effect.pre(() => {
		result;
		visible = CHUNK;
	});

	function grow(event: Event) {
		const el = event.currentTarget as HTMLElement;
		if (visible < (result?.rows.length ?? 0) && el.scrollHeight - el.scrollTop - el.clientHeight < 1000) {
			visible += CHUNK;
		}
	}

	function pending(row: number, column: string): string | null | undefined {
		return edits[row]?.[column];
	}

	function isDirty(row: number, column: string): boolean {
		return edits[row] !== undefined && column in edits[row];
	}

	function shown(row: number, column: string, value: unknown): string {
		const change = pending(row, column);
		if (change !== undefined) return change === null ? 'null' : change;
		return renderCell(value);
	}

	function begin(row: number, column: string, value: unknown) {
		if (!editable) return;

		const change = pending(row, column);
		draft = change !== undefined ? (change ?? '') : value === null ? '' : renderCell(value);
		editing = { row, column };
	}

	function commit() {
		if (!editing) return;
		onedit?.(editing.row, editing.column, draft);
		editing = null;
	}

	function setNull() {
		if (!editing) return;
		onedit?.(editing.row, editing.column, null);
		editing = null;
	}

	function keydown(event: KeyboardEvent) {
		if (event.key === 'Enter') {
			event.preventDefault();
			commit();
		} else if (event.key === 'Escape') {
			event.preventDefault();
			editing = null;
		}
	}
</script>

<section>
	<div class="body" onscroll={grow}>
		{#if error}
			<div class="error">
				<div class="code">{error.code}</div>
				<p class="message">{error.message}</p>
				{#if error.details}
					<dl>
						{#each Object.entries(error.details) as [k, v] (k)}
							<div><dt>{k}</dt><dd>{Array.isArray(v) ? v.join(', ') : v}</dd></div>
						{/each}
					</dl>
				{/if}
			</div>
		{:else if running}
			<div class="blank">
				<span class="glyph spin"><Icon icon={CircleNotchIcon} size="26" /></span>
				<p class="headline">Running</p>
			</div>
		{:else if !connected}
			<div class="blank">
				<span class="glyph"><Icon icon={PlugsIcon} size="26" /></span>
				<p class="headline">Not connected</p>
				<p class="hint">Enter a connection string in the sidebar, or open a saved connection.</p>
			</div>
		{:else if !result}
			<div class="blank">
				<span class="glyph"><Icon icon={PlayIcon} size="26" /></span>
				<p class="headline">Nothing run yet</p>
				<p class="hint">Write a query and press <kbd>⌘</kbd><kbd>↵</kbd>, or open a table from the sidebar.</p>
			</div>
		{:else if result.columns.length === 0}
			<div class="affected">
				<span class="glyph done"><Icon icon={CheckCircleIcon} size="24" /></span>
				<span class="figure">{result.rowsAffected.toLocaleString()}</span>
				<span class="unit">{result.rowsAffected === 1 ? 'row affected' : 'rows affected'}</span>
			</div>
		{:else if result.rows.length === 0}
			<div class="blank">
				<span class="glyph"><Icon icon={TrayIcon} size="26" /></span>
				<p class="headline">No rows</p>
				<p class="hint">The query ran without error and matched nothing.</p>
			</div>
		{:else}
			<table>
				<thead>
					<tr>
						<th class="ordinal"></th>
						<!-- Keyed by position: `select a.id, b.id` returns two columns named id. -->
						{#each result.columns as column, c (c)}
							<th class:sorted={sortBy === column.name}>
								{#if onsort}
									<button class="sort" onclick={() => onsort?.(column.name)}>
										<span class="label">
											<span class=" {cellClass('', column.dataType)}"
												>{glyphOf(column.dataType)}</span
											>
											{column.name}
											{#if keyColumns.includes(column.name)}<span class="pk">PK</span>{/if}
											{#if sortBy === column.name}
												<span class="arrow"><Icon icon={desc ?CaretDownIcon:CaretUpIcon} size="14" /></span>
											{/if}
										</span>
										<span class="type">{column.dataType}</span>
									</button>
								{:else}
									<span class="label">
										<span class=" {cellClass('', column.dataType)}"
											>{glyphOf(column.dataType)}</span
										>
										{column.name}
									</span>
									<!-- <span class="type">{column.dataType}</span> -->
								{/if}
							</th>
						{/each}
					</tr>
				</thead>
				<tbody>
					{#each result.rows.slice(0, visible) as row, i (i)}
						<tr class:changed={edits[i] !== undefined}>
							<td class="ordinal">{i + 1}</td>
							{#each row as value, j (j)}
								{@const column = result.columns[j]?.name ?? ''}
								{@const type = result.columns[j]?.dataType ?? ''}
								{#if editing?.row === i && editing?.column === column}
									<td class="editing">
										<!-- svelte-ignore a11y_autofocus -->
										<input
											bind:value={draft}
											onkeydown={keydown}
											onblur={commit}
											autofocus
											spellcheck="false"
										/>
										<button class="null" onmousedown={setNull} title="Set NULL">∅</button>
									</td>
								{:else}
									<td
										class={isDirty(i, column) ? 'changed-cell' : cellClass(value, type)}
										class:dirty={isDirty(i, column)}
										class:editable
										onclick={() => begin(i, column, value)}
									>
										{shown(i, column, value)}
										{#if references[column] && value !== null && onfollow}
											<button
												class="follow"
												title="Open {references[column].table} where {references[column]
													.column} = {value}"
												onclick={(e) => {
													e.stopPropagation();
													onfollow?.(column, value);
												}}>↗</button
											>
										{/if}
									</td>
								{/if}
							{/each}
						</tr>
					{/each}
				</tbody>
			</table>
		{/if}
	</div>
</section>

<style>
	section {
		display: flex;
		flex-direction: column;
		flex: 1;
		min-height: 0;
		background: var(--surface);
	}

	.body {
		flex: 1;
		min-height: 0;
		overflow: auto;
	}

	.note {
		margin: 0;
		padding: 20px 16px;
		font-size: 13px;
		color: var(--ink-faint);
	}

	table {
		width: 100%;
		border-collapse: collapse;
		font-family: var(--mono);
		font-variant-numeric: tabular-nums;
	}

	thead th {
		position: sticky;
		top: 0;
		z-index: 1;
		padding: 6px 14px 7px;
		text-align: left;
		font-weight: 500;
		white-space: nowrap;
		background: var(--raised);
		border-bottom: 1px solid var(--rule);
	}

	thead th.ordinal {
		padding-right: 12px;
	}


	.sort {
		display: block;
		width: 100%;
		padding: 0;
		text-align: left;
	}

	thead th.sorted {
		color: var(--ink-bright);
	}

	.arrow {
		color: var(--live);
		font-size: 10px;
	}

	.pk {
		font-size: 10px;
		font-weight: 600;
		letter-spacing: 0.06em;
		color: var(--live);
	}

	thead th:has(.sort):hover {
		background: color-mix(in srgb, var(--ink) 8%, var(--raised));
	}

	.label {
		display: flex;
		align-items: center;
		gap: 6px;
		color: var(--ink-bright);
	}

	.type {
		display: block;
		font-size: 11px;
		font-weight: 400;
		color: var(--ink-faint);
	}

	tbody td {
		padding: 0 14px;
		height: var(--row);
		white-space: nowrap;
		border-bottom: 1px solid var(--rule-soft);
	}

	tbody tr:nth-child(even) td {
		background: var(--stripe);
	}

	tbody td.ordinal {
		padding: 0 12px 0 0;
	}

	tbody tr:hover td {
		background: var(--raised);
	}

	tbody tr.changed td.ordinal {
		color: var(--live);
	}

	td.editable {
		cursor: text;
	}

	.follow {
		margin-left: 8px;
		font-size: 11px;
		color: var(--ink-faint);
		opacity: 0;
		transition: opacity var(--tick), color var(--tick);
	}

	tbody tr:hover .follow {
		opacity: 1;
	}

	.follow:hover {
		color: var(--live);
	}

	.changed-cell {
		color: var(--live);
	}

	td.dirty {
		background: color-mix(in srgb, var(--live) 6%, transparent);
	}

	td.editing {
		position: relative;
		padding: 0;
		box-shadow: inset 0 0 0 1px var(--live);
	}

	td.editing input {
		width: 100%;
		height: var(--row);
		padding: 0 30px 0 14px;
		font-family: var(--mono);
		color: var(--ink-bright);
		background: var(--base);
	}

	.null {
		position: absolute;
		top: 0;
		right: 0;
		width: 26px;
		height: var(--row);
		font-size: 13px;
		color: var(--ink-faint);
	}

	.null:hover {
		color: var(--ink-bright);
		background: var(--raised);
	}

	.error {
		margin: 16px;
		padding: 16px 18px;
		background: color-mix(in srgb, var(--alert) 6%, var(--panel));
		border: 1px solid color-mix(in srgb, var(--alert) 30%, transparent);
		border-radius: var(--radius);
	}

	.code {
		font-family: var(--mono);
		font-size: 12px;
		font-weight: 500;
		color: var(--alert);
	}

	.message {
		margin: 8px 0 0;
		max-width: 62ch;
		font-family: var(--mono);
		color: var(--ink);
	}

	dl {
		display: flex;
		flex-wrap: wrap;
		gap: 6px 28px;
		margin: 16px 0 0;
		font-family: var(--mono);
		font-size: 12px;
	}

	dl div {
		display: flex;
		gap: 8px;
	}

	dt {
		color: var(--ink-faint);
	}

	dd {
		margin: 0;
		color: var(--ink-dim);
	}

	.affected {
		display: flex;
		align-items: baseline;
		gap: 12px;
		padding: 26px 16px;
	}

	.figure {
		font-size: 40px;
		font-weight: 600;
		line-height: 1;
		color: var(--live);
		font-variant-numeric: tabular-nums;
	}

	.unit {
		font-size: 13px;
		color: var(--ink-dim);
	}

	.blank {
		display: flex;
		flex-direction: column;
		align-items: center;
		justify-content: center;
		gap: 4px;
		height: 100%;
		min-height: 200px;
		padding: 40px 24px;
		text-align: center;
	}

	.glyph {
		display: flex;
		align-items: center;
		justify-content: center;
		width: 48px;
		height: 48px;
		margin-bottom: 10px;
		color: var(--ink-faint);
		background: var(--surface);
		border: 1px solid var(--rule);
		border-radius: 99px;
	}

	.glyph.done {
		color: var(--live);
		border-color: color-mix(in srgb, var(--live) 30%, transparent);
		background: color-mix(in srgb, var(--live) 10%, transparent);
	}

	@keyframes turn {
		to {
			transform: rotate(360deg);
		}
	}

	.glyph.spin :global(svg) {
		animation: turn 900ms linear infinite;
	}

	@media (prefers-reduced-motion: reduce) {
		.glyph.spin :global(svg) {
			animation: none;
		}
	}

	.headline {
		margin: 0;
		font-size: 14px;
		font-weight: 500;
		color: var(--ink);
	}

	.hint {
		margin: 0;
		max-width: 320px;
		font-size: 12px;
		line-height: 1.65;
		color: var(--ink-faint);
	}

	kbd {
		display: inline-block;
		min-width: 17px;
		padding: 0 4px;
		font-family: var(--mono);
		font-size: 11px;
		color: var(--ink-dim);
		background: var(--panel);
		border: 1px solid var(--rule);
	}
</style>
