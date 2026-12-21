<script lang="ts">
	import Icon from './Icon.svelte';
	import Problem from './Problem.svelte';
	import SparkleIcon from 'phosphor-svelte/lib/SparkleIcon';
	import XIcon from 'phosphor-svelte/lib/XIcon';
	import WarningIcon from 'phosphor-svelte/lib/WarningIcon';
	import ShieldCheckIcon from 'phosphor-svelte/lib/ShieldCheckIcon';
	import { duration } from '$lib/format';
	import type { AiResult, RpcError } from '$lib/rpc';

	let {
		insight,
		running,
		error,
		title,
		ondismiss,
		onopensettings
	}: {
		insight: AiResult | null;
		running: boolean;
		error: RpcError | null;
		title: string;
		ondismiss: () => void;
		onopensettings: () => void;
	} = $props();

	let data = $derived(insight?.result.data ?? {});

	let summary = $derived((data.summary as string) ?? '');
	let steps = $derived((data.steps as string[]) ?? []);
	let warnings = $derived((data.warnings as string[]) ?? []);
	let destructive = $derived(data.destructive === true);

	let columns = $derived(
		(data.columns as { name: string; description: string; confident: boolean }[]) ?? []
	);
	let relationships = $derived((data.relationships as string[]) ?? []);
</script>

<svelte:window
	onkeydown={(e) => {
		if (e.key === 'Escape' && (insight || error || running)) ondismiss();
	}}
/>

{#if insight || error || running}
	<aside class="insight">
		<div class="bar">
			<Icon icon={SparkleIcon} size="var(--icon-sm)" class="crest" />
			<span class="eyebrow">{title}</span>
			{#if insight}
				<span class="meta">
					{insight.result.model} · {duration(insight.result.tookMs)}
				</span>
			{/if}
			<button class="close" onclick={ondismiss} aria-label="Close">
				<Icon icon={XIcon} size="15" />
			</button>
		</div>

		<div class="body">
			{#if running}
				<p class="note">Thinking…</p>
			{:else if error}
				<Problem {error} {onopensettings} />
			{:else}
				{#if summary}
					<p class="summary">{summary}</p>
				{/if}

				{#if destructive}
					<p class="destructive">
						<Icon icon={WarningIcon} size="14" />
						This statement modifies data or schema.
					</p>
				{/if}

				{#if steps.length}
					<ol class="steps">
						{#each steps as step, i (i)}
							<li>{step}</li>
						{/each}
					</ol>
				{/if}

				{#if warnings.length}
					<div class="warnings">
						{#each warnings as warning, i (i)}
							<p>{warning}</p>
						{/each}
					</div>
				{/if}

				{#if columns.length}
					<dl class="columns">
						{#each columns as column, i (i)}
							<div class:guess={!column.confident}>
								<dt>{column.name}</dt>
								<dd>
									{column.description}
									{#if !column.confident}<span class="guessed">inferred</span>{/if}
								</dd>
							</div>
						{/each}
					</dl>
				{/if}

				{#if relationships.length}
					<div class="relations">
						{#each relationships as relation, i (i)}
							<p>{relation}</p>
						{/each}
					</div>
				{/if}

				{#if insight}
					<!-- Shown after the fact as well as before, so what was shared is
					     always checkable next to what came of it. -->
					<p class="sent">
						<Icon icon={ShieldCheckIcon} size="12" />
						Sent {insight.summary}{insight.disclosure.includesData ? ' · included row values' : ' · no row values'}
					</p>
				{/if}
			{/if}
		</div>
	</aside>
{/if}

<style>
	.insight {
		display: flex;
		flex-direction: column;
		flex: none;
		max-height: 44%;
		background: var(--panel);
		border-top: 1px solid var(--rule);
	}

	.bar {
		display: flex;
		align-items: center;
		gap: 10px;
		height: 32px;
		flex: none;
		padding-left: 16px;
		border-bottom: 1px solid var(--rule);
	}

	.bar :global(svg.crest) {
		color: var(--live);
	}

	.meta {
		flex: 1;
		font-size: 11px;
		color: var(--ink-faint);
		font-variant-numeric: tabular-nums;
		overflow: hidden;
		text-overflow: ellipsis;
		white-space: nowrap;
	}

	.close {
		display: flex;
		align-items: center;
		justify-content: center;
		margin-left: auto;
		width: 32px;
		height: 32px;
		color: var(--ink-faint);
	}

	.close:hover {
		color: var(--ink-bright);
		background: var(--raised);
	}

	.body {
		flex: 1;
		min-height: 0;
		overflow-y: auto;
		padding: 12px 16px 16px;
	}

	.note,
	.summary {
		margin: 0;
		font-size: 13px;
		line-height: 1.6;
		color: var(--ink-bright);
	}

	.destructive {
		display: flex;
		align-items: center;
		gap: 8px;
		margin: 10px 0 0;
		padding: 7px 10px;
		font-size: 12px;
		color: var(--caution);
		background: color-mix(in srgb, var(--caution) 8%, transparent);
		border: 1px solid color-mix(in srgb, var(--caution) 30%, transparent);
		border-radius: var(--radius-sm);
	}

	.steps {
		margin: 12px 0 0;
		padding-left: 20px;
		font-size: 12px;
		line-height: 1.7;
		color: var(--ink-dim);
	}

	.steps li {
		padding-left: 4px;
	}

	.steps li::marker {
		font-family: var(--mono);
		font-size: 11px;
		color: var(--ink-faint);
	}

	.warnings {
		margin-top: 12px;
		display: flex;
		flex-direction: column;
		gap: 6px;
	}

	.warnings p {
		margin: 0;
		padding: 6px 9px;
		font-size: 12px;
		line-height: 1.55;
		color: var(--caution);
		background: color-mix(in srgb, var(--caution) 8%, transparent);
		border-radius: var(--radius-sm);
	}

	.columns {
		margin: 12px 0 0;
		display: flex;
		flex-direction: column;
		gap: 5px;
	}

	.columns div {
		display: flex;
		gap: 12px;
		font-size: 12px;
		line-height: 1.55;
	}

	dt {
		flex: none;
		width: 132px;
		font-family: var(--mono);
		color: var(--ink);
		overflow: hidden;
		text-overflow: ellipsis;
		white-space: nowrap;
	}

	dd {
		margin: 0;
		color: var(--ink-dim);
	}

	/* An inferred description is a guess and is marked as one, rather than
	   reading with the same authority as a documented column. */
	.guessed {
		margin-left: 6px;
		padding: 0 6px;
		font-size: 10.5px;
		font-weight: 500;
		color: var(--caution);
		background: color-mix(in srgb, var(--caution) 14%, transparent);
		border-radius: 99px;
	}

	.relations {
		margin-top: 12px;
		display: flex;
		flex-direction: column;
		gap: 4px;
	}

	.relations p {
		margin: 0;
		font-family: var(--mono);
		font-size: 11px;
		color: var(--ink-faint);
	}

	.sent {
		display: flex;
		align-items: center;
		gap: 7px;
		margin: 14px 0 0;
		padding-top: 10px;
		font-size: 11px;
		color: var(--ink-faint);
		border-top: 1px solid var(--rule-soft);
	}
</style>
