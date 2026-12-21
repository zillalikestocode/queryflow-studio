<script lang="ts">
	import { onMount } from 'svelte';

	type Step = { target: string; title: string; body: string };

	// Two parts because the main pane does not exist until a connection does:
	// nothing to point Run or Ask at on first launch.
	const STEPS: Record<'connect' | 'work', Step[]> = {
		connect: [
			{ target: 'dsn', title: 'Paste a connection string', body: 'postgres://… or host=… user=… form. It never leaves this machine.' },
			{ target: 'connect', title: 'Connect', body: 'Opens the database and loads its tables into the sidebar.' },
			{ target: 'save', title: 'Save it for next time', body: 'Saved connections live in your OS keychain and show up below.' },
			{ target: 'ai', title: 'Add your AI key', body: 'Ask, Explain and Describe use your own OpenAI or OpenRouter key. Everything else works without one.' }
		],
		work: [
			{ target: 'schema', title: 'Your tables', body: 'Click one to browse, sort, filter and edit its rows.' },
			{ target: 'run', title: 'Write SQL, then run it', body: '⌘↵ runs the query in the editor. Results appear below.' },
			{ target: 'ask', title: 'Ask in plain English', body: 'Describe what you want and get a query you can preview before running.' },
			{ target: 'insight', title: 'Explain or describe', body: 'Explains the current query, or describes the open table.' },
			{ target: 'export', title: 'Export to CSV', body: 'Writes the current result or the whole filtered table to a file.' }
		]
	};

	let { part, ondone }: { part: 'connect' | 'work'; ondone: () => void } = $props();

	// Steps whose target is not in the DOM (sidebar collapsed, table tab open)
	// are dropped rather than pointing at nothing. Resolved in onMount, not at
	// init: the script runs while the page's tree is still detached, so a
	// querySelector here would find nothing and end the tour before it began.
	let steps = $state<Step[]>([]);
	let i = $state(0);
	let rect = $state<DOMRect | null>(null);
	let card = $state<HTMLElement | null>(null);
	let step = $derived(steps[i]);

	function measure() {
		if (!step) return;
		const el = document.querySelector(`[data-tour="${step.target}"]`);
		rect = el?.getBoundingClientRect() ?? null;
	}

	$effect(() => {
		step;
		measure();
		card?.focus();
	});

	onMount(() => {
		steps = STEPS[part].filter((s) => document.querySelector(`[data-tour="${s.target}"]`));
		if (!steps.length) ondone();
		window.addEventListener('resize', measure);
		return () => window.removeEventListener('resize', measure);
	});

	function next() {
		if (i < steps.length - 1) i += 1;
		else ondone();
	}
	function back() {
		if (i > 0) i -= 1;
	}
	function onkey(e: KeyboardEvent) {
		if (e.key === 'Escape') ondone();
		else if (e.key === 'ArrowRight' || e.key === 'Enter') next();
		else if (e.key === 'ArrowLeft') back();
	}

	const PAD = 6;
	const GAP = 12;
	const W = 280;

	// Prefer the side with room: right of the target, else below, else left.
	let pos = $derived.by(() => {
		if (!rect) return { left: 0, top: 0 };
		const vw = window.innerWidth;
		const vh = window.innerHeight;
		let left = rect.right + GAP;
		let top = rect.top;
		if (left + W > vw - GAP) {
			left = rect.left;
			top = rect.bottom + GAP;
			if (left + W > vw - GAP) left = vw - GAP - W;
		}
		if (top + 140 > vh) top = Math.max(GAP, vh - 140 - GAP);
		return { left, top };
	});
</script>

{#if rect && step}
	<div class="spot" style="left:{rect.left - PAD}px;top:{rect.top - PAD}px;width:{rect.width + PAD * 2}px;height:{rect.height + PAD * 2}px"></div>
	<!-- svelte-ignore a11y_no_noninteractive_tabindex -->
	<div
		class="card"
		role="dialog"
		aria-label={step.title}
		tabindex="0"
		bind:this={card}
		onkeydown={onkey}
		style="left:{pos.left}px;top:{pos.top}px;width:{W}px"
	>
		<span class="title">{step.title}</span>
		<span class="body">{step.body}</span>
		<span class="foot">
			<span class="dots" aria-label="Step {i + 1} of {steps.length}">
				{#each steps as _, n}<i class:on={n === i}></i>{/each}
			</span>
			<button class="skip" onclick={ondone}>Skip</button>
			{#if i > 0}<button class="btn sm" onclick={back}>Back</button>{/if}
			<button class="btn primary sm" onclick={next}>{i === steps.length - 1 ? 'Done' : 'Next'}</button>
		</span>
	</div>
{/if}

<style>
	/* One box-shadow dims everything but the target; no mask, no SVG. */
	.spot {
		position: fixed;
		z-index: 50;
		pointer-events: none;
		border-radius: var(--radius);
		outline: 1px solid color-mix(in srgb, var(--live) 70%, transparent);
		box-shadow: 0 0 0 9999px rgb(0 0 0 / 55%);
		transition: all var(--tick) ease-out;
	}

	.card {
		position: fixed;
		z-index: 51;
		display: flex;
		flex-direction: column;
		gap: 4px;
		padding: 12px 14px;
		background: var(--panel);
		border: 1px solid var(--rule-strong);
		border-radius: var(--radius);
		box-shadow: var(--shadow-pop);
		outline: none;
		transition: left var(--tick) ease-out, top var(--tick) ease-out;
	}

	.card:focus-visible {
		border-color: var(--live);
	}

	.title {
		font-size: 12.5px;
		font-weight: 600;
		color: var(--ink-bright);
	}

	.body {
		font-size: 12px;
		line-height: 1.55;
		color: var(--ink-dim);
	}

	.foot {
		display: flex;
		align-items: center;
		gap: 6px;
		margin-top: 8px;
	}

	.dots {
		display: flex;
		gap: 4px;
		flex: 1;
	}

	.dots i {
		width: 5px;
		height: 5px;
		border-radius: 99px;
		background: var(--rule-strong);
	}

	.dots i.on {
		background: var(--live);
	}

	.skip {
		padding: 3px 6px;
		font-size: 11.5px;
		color: var(--ink-faint);
		border-radius: var(--radius-sm);
	}

	.skip:hover {
		color: var(--ink-bright);
		background: var(--raised);
	}

	@media (prefers-reduced-motion: reduce) {
		.spot,
		.card {
			transition: none;
		}
	}
</style>
