<script lang="ts">
	import { format } from 'sql-formatter';
	import { paint } from '$lib/sql-paint';

	let {
		sql = $bindable(),
		running,
		connected,
		onrun
	}: {
		sql: string;
		running: boolean;
		connected: boolean;
		onrun: () => void;
	} = $props();

	let lines = $derived(sql.split('\n').length);
	let painted = $derived(paint(sql));
	let top = $state(0);
	let left = $state(0);
	let area: HTMLTextAreaElement | undefined = $state();

	// Formatting replaces the whole text, so the caret goes to the end rather
	// than to a position that no longer corresponds to anything. Errors are
	// swallowed: the formatter throws on SQL it cannot parse, and a half-typed
	// statement is the normal state of an editor, not a failure to report.
	function beautify() {
		if (!sql.trim()) return;
		try {
			sql = format(sql, { language: 'postgresql', keywordCase: 'lower', tabWidth: 2 });
			area?.focus();
		} catch {
			// Leave the text as typed.
		}
	}

	function keydown(event: KeyboardEvent) {
		if ((event.metaKey || event.ctrlKey) && event.key === 'Enter') {
			event.preventDefault();
			if (connected && !running) onrun();
		} else if (event.shiftKey && event.altKey && event.code === 'KeyF') {
			event.preventDefault();
			beautify();
		}
	}

	function scrolled(e: Event) {
		const el = e.currentTarget as HTMLTextAreaElement;
		top = el.scrollTop;
		left = el.scrollLeft;
	}
</script>

<section>
	<div class="pane">
		<div class="gutter" style:transform="translateY({-top}px)">
			{#each { length: lines } as _, i (i)}
				<span>{i + 1}</span>
			{/each}
		</div>

		<!-- The textarea keeps every editing behaviour (undo, selection, IME);
		     it is just transparent, and the painted copy sits underneath. Both
		     share font, padding and line-height so glyphs land on the same
		     pixels. -->
		<div class="layers">
			<pre class="paint" aria-hidden="true" style:transform="translate({-left}px, {-top}px)">{@html painted}</pre>
			<textarea
				bind:this={area}
				bind:value={sql}
				onscroll={scrolled}
				onkeydown={keydown}
				spellcheck="false"
				autocomplete="off"
				placeholder="select * from …"
			></textarea>
		</div>

		{#if sql.trim()}
			<button class="fmt" onclick={beautify} title="Format SQL (Shift+Alt+F)">Format</button>
		{/if}
	</div>
</section>

<style>
	section {
		display: flex;
		flex-direction: column;
		flex: none;
		background: var(--surface);
		border-bottom: 1px solid var(--rule);
	}

	.pane {
		position: relative;
		display: flex;
		height: 172px;
		overflow: hidden;
		background: var(--surface);
	}

	.gutter {
		font-family: var(--mono);
		display: flex;
		flex-direction: column;
		width: var(--gutter);
		flex: none;
		padding: 12px 12px 0 0;
		text-align: right;
		color: var(--ink-faint);
		background: var(--panel);
		border-right: 1px solid var(--rule-soft);
		font-variant-numeric: tabular-nums;
		user-select: none;
	}

	.gutter span {
		line-height: 21px;
	}

	.layers {
		position: relative;
		flex: 1;
		min-width: 0;
		overflow: hidden;
	}

	.paint,
	textarea {
		font-family: var(--mono);
		font-size: inherit;
		margin: 0;
		padding: 12px 16px;
		line-height: 21px;
		white-space: pre;
		tab-size: 4;
	}

	.paint {
		position: absolute;
		inset: 0;
		color: var(--ink-bright);
		pointer-events: none;
		overflow: hidden;
	}

	textarea {
		position: relative;
		width: 100%;
		height: 100%;
		color: transparent;
		caret-color: var(--ink-bright);
		background: transparent;
		resize: none;
		overflow: auto;
	}

	textarea::placeholder {
		color: var(--ink-faint);
	}

	textarea::selection {
		background: color-mix(in srgb, var(--live) 28%, transparent);
	}

	/* Same four colours the result grid uses for the same kinds of value, so
	   a string literal in the editor matches a text cell below it. */
	.paint :global(.k) {
		font-style: normal;
		color: var(--t-struct);
	}

	.paint :global(.f) {
		font-style: normal;
		color: var(--t-date);
	}

	.paint :global(.s) {
		font-style: normal;
		color: var(--t-text);
	}

	.paint :global(.n) {
		font-style: normal;
		color: var(--t-number);
	}

	.paint :global(.q) {
		font-style: normal;
		color: var(--t-bool);
	}

	.paint :global(.c) {
		color: var(--ink-faint);
	}

	.fmt {
		position: absolute;
		top: 8px;
		right: 12px;
		padding: 2px 8px;
		font-size: 11px;
		color: var(--ink-faint);
		background: var(--panel);
		border: 1px solid var(--rule);
		border-radius: var(--radius-sm);
		opacity: 0;
		transition: opacity var(--tick);
	}

	.pane:hover .fmt,
	.pane:focus-within .fmt,
	.fmt:focus-visible {
		opacity: 1;
	}

	.fmt:hover {
		color: var(--ink);
		background: var(--raised);
	}
</style>
