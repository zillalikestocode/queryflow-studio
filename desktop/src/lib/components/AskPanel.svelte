<script lang="ts">
	import Icon from './Icon.svelte';
	import Problem from './Problem.svelte';
	import {
		SparklesIcon,
		ArrowRight01Icon,
		Loading03Icon,
		ShieldKeyIcon,
		Alert02Icon,
		TextIndent01Icon,
		Table01Icon
	} from '@hugeicons/core-free-icons';
	import type { AiPreview, AiResult, RpcError } from '$lib/rpc';
	import { paint } from '$lib/sql-paint';

	let {
		connected,
		signedIn,
		samplesAllowed,
		tableName,
		onpreview,
		onrun,
		onuse,
		onupgrade
	}: {
		connected: boolean;
		signedIn: boolean;
		samplesAllowed: boolean;
		tableName: string | null;
		onpreview: (question: string, includeSamples: boolean) => Promise<AiPreview>;
		onrun: (question: string, includeSamples: boolean) => Promise<AiResult>;
		onuse: (sql: string) => void;
		onupgrade: () => void;
	} = $props();

	let open = $state(false);
	let question = $state('');
	let includeSamples = $state(false);
	let running = $state(false);
	let preview = $state<AiPreview | null>(null);
	let answer = $state<AiResult | null>(null);
	let problem = $state<RpcError | null>(null);

	let sql = $derived((answer?.result.data.sql as string) ?? '');
	let explanation = $derived((answer?.result.data.explanation as string) ?? '');
	let notes = $derived((answer?.result.data.notes as string) ?? '');
	let destructive = $derived(answer?.result.data.destructive === true);

	let hasQuestion = $derived(question.trim() !== '');

	// The disclosure is re-fetched whenever the request would change, so what
	// is shown always describes the request about to be made, not the last one.
	async function refresh() {
		problem = null;
		if (!connected || !hasQuestion) {
			preview = null;
			return;
		}
		try {
			preview = await onpreview(question, includeSamples);
		} catch (err) {
			preview = null;
			problem = err as RpcError;
		}
	}

	$effect(() => {
		includeSamples;
		hasQuestion;
		if (connected) refresh();
	});

	async function ask() {
		if (!question.trim() || running) return;
		running = true;
		problem = null;
		answer = null;
		try {
			answer = await onrun(question, includeSamples);
		} catch (err) {
			problem = err as RpcError;
		} finally {
			running = false;
		}
	}

	// "public.customers, billing.invoices and 6 more" — one line, no chips,
	// because the footer is a status line and a list would make it a panel.
	function tablesLine(names: string[]): string {
		const head = names.slice(0, 2).join(', ');
		const rest = names.length - 2;
		return rest > 0 ? `${head} and ${rest} more` : head;
	}

	// One-to-three rows: grows with the question, never past three, so the
	// panel stays a bar rather than turning into a second editor.
	let rows = $derived(Math.min(3, Math.max(1, question.split('\n').length)));
</script>

<section class="ask" class:open>
	<button class="head" data-tour="ask" aria-expanded={open} onclick={() => (open = !open)}>
		<span class="chev" aria-hidden="true"><Icon icon={ArrowRight01Icon} size="14" /></span>
		<span class="spark"><Icon icon={SparklesIcon} size="var(--icon-sm)" /></span>
		<span class="title">Ask</span>
		{#if !open}
			<span class="peek">{answer && sql ? question : 'Ask for a query in plain English'}</span>
		{:else if answer}
			<span class="meta">{answer.result.tookMs}ms · {answer.result.remaining} left today</span>
		{/if}
	</button>

	{#if !open}
		<!-- collapsed -->
	{:else if !connected}
		<p class="note">Connect to a database to ask about it.</p>
	{:else if !signedIn}
		<p class="note">Sign in to use AI features.</p>
	{:else}
		<div class="bar" class:running>
			<!-- svelte-ignore a11y_autofocus -->
			<textarea
				bind:value={question}
				{rows}
				autofocus
				spellcheck="false"
				placeholder="Ask for a query in plain English…"
				onkeydown={(e) => {
					if (e.key === 'Enter' && (e.metaKey || e.ctrlKey)) {
						e.preventDefault();
						ask();
					}
				}}
			></textarea>

			{#if running}
				<span class="spin" aria-label="Asking"><Icon icon={Loading03Icon} size="14" /></span>
			{:else}
				<button class="go" onclick={ask} disabled={!hasQuestion} title="Ask">
					<kbd>⌘</kbd><kbd>↵</kbd>
				</button>
			{/if}
		</div>

		<!-- The promise that the UI is explicit about what leaves the machine,
		     kept in the bar's footer before the request is made. -->
		<div class="foot">
			{#if preview}
				<span class="sends" class:data={preview.disclosure.includesData}>
					<Icon icon={preview.disclosure.includesData ? Alert02Icon : ShieldKeyIcon} size="12" />
					<span class="what">
						Sends {preview.summary}{preview.disclosure.includesData ? ', including row values' : ', no row values'}
						{#if preview.disclosure.tables.length}
							<span class="dim">— {tablesLine(preview.disclosure.tables)}</span>
						{/if}
					</span>
				</span>
			{:else}
				<span class="sends idle">Sends your schema's names and types, never rows — unless you choose to.</span>
			{/if}

			<!-- On free the toggle is an upgrade entry point rather than a request
			     that fails after a round trip. The cloud still gates it; this
			     only spares the wait. -->
			<button
				class="opt"
				aria-pressed={includeSamples}
				disabled={!tableName}
				onclick={() => (samplesAllowed ? (includeSamples = !includeSamples) : onupgrade())}
				title={!tableName
					? 'Open a table to include sample rows'
					: samplesAllowed
						? `Include up to 5 rows from ${tableName}`
						: 'Sample rows are on the Pro plan'}
			>
				<Icon icon={Table01Icon} size="12" />
				{tableName ? `Rows from ${tableName.split('.').pop()}` : 'Sample rows'}
				{#if !samplesAllowed}<span class="pro">Pro</span>{/if}
			</button>
		</div>

		{#if preview?.disclosure.note}
			<p class="note small">{preview.disclosure.note}</p>
		{/if}

		{#if problem}
			<Problem error={problem} {onupgrade} />
		{/if}

		{#if answer && sql}
			<div class="answer">
				<pre class="sql">{@html paint(sql)}</pre>
				{#if explanation}<p class="explain">{explanation}</p>{/if}
				{#if notes}<p class="note small">{notes}</p>{/if}
				<div class="actions">
					{#if destructive}
						<span class="warn"><Icon icon={Alert02Icon} size="12" /> This statement changes data</span>
					{/if}
					<button class="use" onclick={() => onuse(sql)}>
						<Icon icon={TextIndent01Icon} size="var(--icon-sm)" />
						Put in editor
					</button>
				</div>
			</div>
		{:else if answer}
			<p class="note small">{notes || 'No statement could be written from this schema.'}</p>
		{/if}
	{/if}
</section>

<style>
	.ask {
		display: flex;
		flex-direction: column;
		flex: none;
		gap: 8px;
		max-height: 46vh;
		overflow-y: auto;
		padding: 6px 16px 8px;
		background: var(--surface);
		border-bottom: 1px solid var(--rule);
	}

	.ask.open {
		padding-bottom: 12px;
	}

	.head {
		display: flex;
		align-items: center;
		gap: 7px;
		width: calc(100% + 8px);
		min-width: 0;
		height: 28px;
		margin: 0 -4px;
		padding: 0 6px 0 4px;
		text-align: left;
		border-radius: var(--radius-sm);
		transition: background var(--tick);
	}

	.head:hover {
		background: var(--raised);
	}

	/* One chevron that turns, rather than two icons swapped: the motion is
	   the answer to the click, and it says which way the row will go. */
	.chev {
		display: flex;
		color: var(--ink-faint);
		transition: transform var(--tick);
	}

	.head[aria-expanded='true'] .chev {
		transform: rotate(90deg);
	}

	@media (prefers-reduced-motion: reduce) {
		.chev {
			transition: none;
		}
	}

	.spark {
		display: flex;
		color: var(--live);
	}

	.title {
		font-size: 12px;
		font-weight: 500;
		color: var(--ink);
	}

	.ask.open .head {
		margin-bottom: 2px;
	}

	/* Collapsed with an answer: the question stays visible so the bar still
	   says what it holds. */
	.peek {
		flex: 1;
		min-width: 0;
		margin-left: 4px;
		font-size: 12px;
		color: var(--ink-faint);
		overflow: hidden;
		text-overflow: ellipsis;
		white-space: nowrap;
	}

	.meta {
		margin-left: auto;
		font-size: 11px;
		color: var(--ink-faint);
		font-variant-numeric: tabular-nums;
		white-space: nowrap;
	}

	/* The command bar: one lit field, the shortcut on the right edge, and
	   nothing else competing with the caret. */
	.bar {
		display: flex;
		align-items: flex-end;
		gap: 10px;
		padding: 8px 10px 8px 14px;
		background: var(--base);
		border: 1px solid var(--rule-strong);
		border-radius: var(--radius);
		transition: border-color var(--tick), box-shadow var(--tick);
	}

	.bar:focus-within {
		border-color: color-mix(in srgb, var(--live) 55%, transparent);
		box-shadow: 0 0 0 3px color-mix(in srgb, var(--live) 10%, transparent);
	}

	textarea {
		flex: 1;
		min-width: 0;
		padding: 3px 0;
		font-family: var(--sans);
		font-size: 13.5px;
		line-height: 1.5;
		color: var(--ink-bright);
		background: transparent;
		border: 0;
		resize: none;
	}

	textarea:focus {
		outline: none;
	}

	textarea::placeholder {
		color: var(--ink-faint);
	}

	.go {
		display: flex;
		gap: 3px;
		flex: none;
		padding: 3px;
		margin-bottom: 1px;
		border-radius: var(--radius-sm);
		transition: opacity var(--tick), background var(--tick);
	}

	.go kbd {
		display: inline-flex;
		align-items: center;
		justify-content: center;
		min-width: 20px;
		height: 20px;
		padding: 0 5px;
		font-family: var(--sans);
		font-size: 11px;
		color: var(--ink-dim);
		background: var(--raised);
		border: 1px solid var(--rule);
		border-bottom-width: 2px;
		border-radius: 5px;
	}

	.go:disabled {
		opacity: 0.45;
		cursor: default;
	}

	.go:hover:not(:disabled) kbd {
		color: var(--ink-bright);
	}

	.go:active:not(:disabled) kbd {
		border-bottom-width: 1px;
		transform: translateY(1px);
	}

	.spin {
		display: flex;
		flex: none;
		margin: 0 6px 5px 0;
		color: var(--live);
		animation: turn 1s linear infinite;
	}

	@keyframes turn {
		to {
			transform: rotate(360deg);
		}
	}

	@media (prefers-reduced-motion: reduce) {
		.spin {
			animation: none;
		}
	}

	/* Footer: status left, one toggle right — Raycast's bottom strip. */
	.foot {
		display: flex;
		align-items: center;
		justify-content: space-between;
		gap: 12px;
		min-height: 22px;
		padding: 0 2px;
	}

	.sends {
		display: flex;
		align-items: center;
		gap: 6px;
		min-width: 0;
		font-size: 11.5px;
		color: var(--ink-dim);
	}

	.sends :global(svg) {
		flex: none;
		color: var(--live);
	}

	.sends.data :global(svg) {
		color: var(--caution);
	}

	.sends.data .what {
		color: var(--caution);
	}

	.sends.idle {
		color: var(--ink-faint);
	}

	.what {
		overflow: hidden;
		text-overflow: ellipsis;
		white-space: nowrap;
	}

	.dim {
		color: var(--ink-faint);
	}

	.opt .pro {
		padding: 0 5px;
		font-size: 10px;
		font-weight: 600;
		line-height: 15px;
		color: var(--base);
		background: var(--live);
		border-radius: 99px;
	}

	.opt {
		display: flex;
		align-items: center;
		gap: 6px;
		flex: none;
		height: 22px;
		padding: 0 8px;
		font-size: 11.5px;
		font-weight: 500;
		white-space: nowrap;
		color: var(--ink-faint);
		border: 1px solid var(--rule);
		border-radius: 99px;
		transition: color var(--tick), background var(--tick), border-color var(--tick);
	}

	.opt:hover:not(:disabled) {
		color: var(--ink);
		border-color: var(--rule-strong);
	}

	.opt[aria-pressed='true'] {
		color: var(--caution);
		background: color-mix(in srgb, var(--caution) 10%, transparent);
		border-color: color-mix(in srgb, var(--caution) 35%, transparent);
	}

	.opt:disabled {
		opacity: 0.5;
		cursor: default;
	}

	.note {
		margin: 0;
		font-size: 12.5px;
		color: var(--ink-dim);
	}

	.note.small {
		font-size: 11.5px;
		color: var(--ink-faint);
	}

	.answer {
		display: flex;
		flex-direction: column;
		gap: 8px;
		padding-top: 10px;
		border-top: 1px solid var(--rule-soft);
	}

	.sql {
		margin: 0;
		padding: 10px 12px;
		font-family: var(--mono);
		font-size: 12px;
		line-height: 1.6;
		color: var(--ink-bright);
		white-space: pre;
		overflow-x: auto;
		background: var(--base);
		border: 1px solid var(--rule);
		border-radius: var(--radius-sm);
	}

	.sql :global(.k) {
		font-style: normal;
		color: var(--t-struct);
	}

	.sql :global(.f) {
		font-style: normal;
		color: var(--t-date);
	}

	.sql :global(.s) {
		font-style: normal;
		color: var(--t-text);
	}

	.sql :global(.n) {
		font-style: normal;
		color: var(--t-number);
	}

	.sql :global(.q) {
		font-style: normal;
		color: var(--t-bool);
	}

	.sql :global(.c) {
		color: var(--ink-faint);
	}

	.explain {
		margin: 0;
		font-size: 12.5px;
		line-height: 1.55;
		color: var(--ink-dim);
	}

	.actions {
		display: flex;
		align-items: center;
		justify-content: flex-end;
		gap: 12px;
	}

	.warn {
		display: flex;
		align-items: center;
		gap: 6px;
		margin-right: auto;
		font-size: 11.5px;
		color: var(--caution);
	}

	.use {
		display: flex;
		align-items: center;
		gap: 6px;
		height: 26px;
		padding: 0 10px;
		font-size: 12px;
		font-weight: 500;
		color: var(--live);
		background: color-mix(in srgb, var(--live) 10%, transparent);
		border-radius: var(--radius-sm);
		transition: background var(--tick);
	}

	.use:hover {
		background: color-mix(in srgb, var(--live) 18%, transparent);
	}
</style>
