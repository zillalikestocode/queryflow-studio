<script lang="ts" module>
	export const DEFAULT_HEIGHT = 172;
</script>

<script lang="ts">
	import { format } from 'sql-formatter';
	import { paint } from '$lib/sql-paint';

	let {
		sql = $bindable(),
		height = $bindable(DEFAULT_HEIGHT),
		running,
		connected,
		onrun
	}: {
		sql: string;
		height?: number;
		running: boolean;
		connected: boolean;
		onrun: () => void;
	} = $props();

	let lines = $derived(sql.split('\n').length);
	let painted = $derived(paint(sql));
	let top = $state(0);
	let left = $state(0);
	let area: HTMLTextAreaElement | undefined = $state();

	// Three lines is the floor: enough to see a statement's shape. The ceiling
	// leaves room for at least a few result rows below. Same grip pattern as
	// the sidebar, on the other axis.
	const MIN = 63;
	const LINE = 21;
	let dragging = $state(false);
	let startY = 0;
	let startHeight = 0;

	function max(): number {
		return Math.max(MIN, window.innerHeight - 260);
	}

	function clamp(h: number): number {
		return Math.min(max(), Math.max(MIN, Math.round(h)));
	}

	function startResize(event: PointerEvent) {
		event.preventDefault();
		dragging = true;
		startY = event.clientY;
		startHeight = height;
		(event.target as HTMLElement).setPointerCapture(event.pointerId);
	}

	$effect(() => {
		document.body.classList.toggle('resizing-y', dragging);
		return () => document.body.classList.remove('resizing-y');
	});

	function resize(event: PointerEvent) {
		if (!dragging) return;
		height = clamp(startHeight + event.clientY - startY);
	}

	function endResize(event: PointerEvent) {
		dragging = false;
		(event.target as HTMLElement).releasePointerCapture(event.pointerId);
	}

	// Arrow keys move one line at a time, so the grip is usable without a mouse.
	function gripKey(event: KeyboardEvent) {
		if (event.key === 'ArrowUp' || event.key === 'ArrowDown') {
			event.preventDefault();
			height = clamp(height + (event.key === 'ArrowDown' ? LINE : -LINE));
		}
	}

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
	<div class="pane" style:height="{height}px">
		<div class="gutter">
			<div class="nums" style:transform="translateY({-top}px)">
				{#each { length: lines } as _, i (i)}
					<span>{i + 1}</span>
				{/each}
			</div>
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

	<!-- The seam between editor and results is the handle; it draws nothing
	     until touched, so the layout stays as quiet as before. A focusable
	     separator is the ARIA pattern for a resize handle; Svelte's a11y rule
	     does not know that, hence the ignores. -->
	<!-- svelte-ignore a11y_no_noninteractive_tabindex, a11y_no_noninteractive_element_interactions -->
	<div
		class="grip"
		class:dragging
		role="separator"
		aria-orientation="horizontal"
		aria-label="Editor height"
		aria-valuenow={height}
		aria-valuemin={MIN}
		tabindex="0"
		onpointerdown={startResize}
		onpointermove={resize}
		onpointerup={endResize}
		onkeydown={gripKey}
		ondblclick={() => (height = DEFAULT_HEIGHT)}
		title="Drag to resize · double-click to reset"
	></div>
</section>

<style>
	section {
		position: relative;
		display: flex;
		flex-direction: column;
		flex: none;
		background: var(--surface);
		border-bottom: 1px solid var(--rule);
	}

	.pane {
		position: relative;
		display: flex;
		overflow: hidden;
		background: var(--surface);
	}

	.grip {
		position: absolute;
		inset: auto 0 -3px 0;
		height: 6px;
		cursor: row-resize;
		z-index: 2;
	}

	.grip:hover,
	.grip.dragging,
	.grip:focus-visible {
		background: color-mix(in srgb, var(--live) 45%, transparent);
		outline: none;
	}

	/* The box stays put so its background and border always fill the pane;
	   only the numbers inside move with the scroll. */
	.gutter {
		width: var(--gutter);
		flex: none;
		overflow: hidden;
		background: var(--panel);
		border-right: 1px solid var(--rule-soft);
		user-select: none;
	}

	.nums {
		font-family: var(--mono);
		display: flex;
		flex-direction: column;
		padding: 12px 12px 0 0;
		text-align: right;
		color: var(--ink-faint);
		font-variant-numeric: tabular-nums;
	}

	.nums span {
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

	/* Sized by its content, not pinned to the pane: with inset: 0 the box was
	   the visible size, so translating it by the scroll offset pushed the
	   scrolled-past lines outside its own box and overflow: hidden clipped
	   them — text past the first screenful looked missing. .layers clips. */
	.paint {
		position: absolute;
		top: 0;
		left: 0;
		min-width: 100%;
		min-height: 100%;
		color: var(--ink-bright);
		pointer-events: none;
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
