<script lang="ts">
	import Icon from './Icon.svelte';
	import DatabaseIcon from 'phosphor-svelte/lib/DatabaseIcon';
	import TableIcon from 'phosphor-svelte/lib/TableIcon';
	import { cellClass, glyphOf } from '$lib/datatype';
	import { compactCount } from '$lib/format';
	import type { Database, Table } from '$lib/rpc';

	let {
		schema,
		loading,
		onpick
	}: {
		schema: Database | null;
		loading: boolean;
		onpick: (table: Table) => void;
	} = $props();

	let open = $state<Record<string, boolean>>({});

	const key = (t: Table) => `${t.schema}.${t.name}`;

	let groups = $derived.by(() => {
		if (!schema) return [];
		const map = new Map<string, Table[]>();

		for (const table of schema.tables) {
			const list = map.get(table.schema) ?? [];
			list.push(table);
			map.set(table.schema, list);
		}
		return [...map.entries()].sort(([a], [b]) => a.localeCompare(b));
	});

	function rows(table: Table): { text: string; unknown: boolean } {
		return { text: compactCount(table.rowCount), unknown: table.rowCount < 0 };
	}

	const badge: Record<string, string> = {
		view: 'V',
		materialized_view: 'M',
		partitioned_table: 'P',
		foreign_table: 'F'
	};
</script>

<section class="panel" data-tour="schema">
	<div class="head">
		<span class="label">
			<Icon icon={DatabaseIcon} size="var(--icon-sm)" />
			<span class="eyebrow">Schema</span>
		</span>
		{#if schema}<span class="count">{schema.tables.length}</span>{/if}
	</div>

	<div class="body">
		{#if loading}
			<p class="note">Reading catalog…</p>
		{:else if !schema}
			<p class="note">Connect to load the schema.</p>
		{:else if schema.tables.length === 0}
			<p class="note">
				<strong>{schema.name}</strong> has no tables.
			</p>
			<p class="note hint">
				Create one from the query editor, or connect to a different database. Tables in schemas you
				lack <code>USAGE</code> on are not listed.
			</p>
		{:else}
			{#each groups as [name, tables] (name)}
				<div class="group">
					<div class="group-head">
						<span>{name}</span>
						<span class="count">{tables.length}</span>
					</div>

					{#each tables as table (key(table))}
						<div class="entry">
							<button
								class="table"
								class:open={open[key(table)]}
								onclick={() => (open[key(table)] = !open[key(table)])}
								ondblclick={() => onpick(table)}
							>
								<span class="name">
									<Icon icon={TableIcon} size="var(--icon-sm)" class="tick" />
									<span class="text" title={table.name}>{table.name}</span>
									{#if badge[table.kind]}<span class="kind">{badge[table.kind]}</span>{/if}
								</span>
								{#if rows(table).unknown}
									<span class="rows unknown">unknown</span>
								{:else}
									<span class="rows">{rows(table).text}</span>
								{/if}
							</button>

							{#if open[key(table)]}
								<ul>
									{#each table.columns as column (column.name)}
										<li>
											<span class="ordinal">{column.position}</span>
											<span class=" {cellClass('', column.dataType)}"
												>{glyphOf(column.dataType)}</span
											>
											<span class="col" class:pk={column.isPrimaryKey}>{column.name}</span>
											<span class="type">{column.dataType}</span>
											{#if column.isPrimaryKey}<span class="pkmark">PK</span>{/if}
											{#if column.isForeignKey}<span class="fkmark">FK</span>{/if}
										</li>
									{/each}
								</ul>
							{/if}
						</div>
					{/each}
				</div>
			{/each}
		{/if}
	</div>
</section>

<style>
	.panel {
		display: flex;
		flex-direction: column;
		flex: 1;
		min-height: 148px;
		overflow: hidden;
	}

	.head {
		display: flex;
		align-items: center;
		justify-content: space-between;
		gap: 8px;
		height: 32px;
		flex: none;
		padding: 0 12px 0 14px;
		border-bottom: 1px solid var(--rule);
	}

	.label {
		display: flex;
		align-items: center;
		gap: 8px;
		min-width: 0;
		color: var(--ink-dim);
	}

	.empty {
		margin: 0;
		padding: 22px 14px 0;
		display: flex;
		justify-content: center;
		color: var(--ink-faint);
		opacity: 0.55;
	}

	.table :global(svg.tick) {
		color: var(--ink-faint);
		transition: color var(--tick);
	}

	.table:hover :global(svg.tick),
	.table.open :global(svg.tick) {
		color: var(--live);
	}

	.body {
		flex: 1;
		overflow-y: auto;
	}

	.note {
		margin: 0;
		padding: 16px 14px 0;
		font-family: var(--sans);
		font-size: 13px;
		line-height: 1.6;
		color: var(--ink-dim);
	}

	.note strong {
		font-family: var(--mono);
		font-weight: 500;
		color: var(--ink-bright);
	}

	.note.hint {
		padding-top: 8px;
		font-size: 12px;
		color: var(--ink-faint);
	}

	.note code {
		font-family: var(--mono);
		font-size: 11px;
		color: var(--ink-dim);
	}

	.group-head {
		display: flex;
		align-items: center;
		gap: 7px;
		justify-content: space-between;
		padding: 14px 14px 5px;
		font-size: 11.5px;
		font-weight: 500;
		color: var(--ink-faint);
	}

	.group-head span:nth-of-type(1) {
		flex: 1;
		min-width: 0;
		overflow: hidden;
		text-overflow: ellipsis;
		white-space: nowrap;
	}

	.count {
		flex: none;
		color: var(--ink-faint);
		font-variant-numeric: tabular-nums;
	}

	.table {
		font-family: var(--mono);
		display: flex;
		align-items: center;
		justify-content: space-between;
		gap: 10px;
		height: var(--row);
		padding: 0 8px 0 16px;
		text-align: left;
		color: var(--ink-dim);
		margin: 0 6px;
		width: calc(100% - 12px);
		border-radius: var(--radius-sm);
		transition: color var(--tick), background var(--tick);
	}

	.table:hover {
		background: var(--raised);
		color: var(--ink);
	}

	.table.open {
		color: var(--ink-bright);
		background: var(--raised);
	}

	.table .name {
		display: flex;
		align-items: center;
		gap: 7px;
		min-width: 0;
	}

	/* Ellipsis needs its own box: a flex container clips its text instead. */
	.text {
		min-width: 0;
		overflow: hidden;
		text-overflow: ellipsis;
		white-space: nowrap;
	}

	.kind {
		flex: none;
		padding: 0 3px;
		font-size: 10px;
		font-weight: 600;
		color: var(--ink-faint);
		background: var(--raised);
		border-radius: 3px;
	}

	.rows {
		flex: none;
		font-size: 12px;
		color: var(--ink-faint);
		font-variant-numeric: tabular-nums;
	}

	.rows.unknown {
		font-size: 11px;
		color: color-mix(in srgb, var(--caution) 62%, transparent);
	}

	ul {
		margin: 0;
		padding: 2px 0 6px;
		list-style: none;
		background: var(--base);
		border-top: 1px solid var(--rule-soft);
		border-bottom: 1px solid var(--rule-soft);
	}

	li {
		display: flex;
		align-items: baseline;
		gap: 7px;
		font-family: var(--mono);
		height: 23px;
		padding-right: 14px;
		font-size: 12px;
	}

	.col {
		flex: 0 1 auto;
		color: var(--ink-dim);
		min-width: 0;
		overflow: hidden;
		text-overflow: ellipsis;
		white-space: nowrap;
	}

	.col.pk {
		color: var(--ink);
	}

	.type {
		flex: 1 1 0;
		min-width: 0;
		overflow: hidden;
		text-overflow: ellipsis;
		white-space: nowrap;
		color: var(--ink-faint);
	}

	.pkmark,
	.fkmark {
		flex: none;
		font-size: 10px;
		font-weight: 600;
		letter-spacing: 0.06em;
	}

	.pkmark {
		color: var(--live);
	}

	.fkmark {
		color: var(--ink-faint);
	}
</style>
