<script lang="ts">
	import Icon from './Icon.svelte';
	import { SparklesIcon } from '@hugeicons/core-free-icons';
	import { AI_PROVIDERS, type AiSettings } from '$lib/rpc';

	let { settings, onopen }: { settings: AiSettings | null; onopen: () => void } = $props();

	let configured = $derived(settings?.configured === true);
	let name = $derived(AI_PROVIDERS.find((p) => p.id === settings?.provider)?.name ?? '');
</script>

<!-- One door to Settings: the AI key and the About/updates section both live
     there, so this row is useful whether or not AI is set up. -->
<section class="ai" data-tour="ai">
	<button class="row" onclick={onopen} title="Settings">
		<span class="glyph" class:dim={!configured}><Icon icon={SparklesIcon} size="15" /></span>
		<span class="lines">
			{#if configured}
				<span class="title">AI · {name}</span>
				<span class="sub mono" title={settings?.model}>{settings?.model}</span>
			{:else}
				<span class="title">Set up AI</span>
				<span class="sub">Add your OpenAI or OpenRouter key</span>
			{/if}
		</span>
	</button>
</section>

<style>
	.ai {
		flex: none;
		padding: 8px;
		border-top: 1px solid var(--rule);
	}

	.row {
		display: flex;
		align-items: center;
		gap: 10px;
		width: 100%;
		padding: 6px 6px 6px 8px;
		text-align: left;
		border-radius: var(--radius-sm);
	}

	.row:hover {
		background: var(--raised);
	}

	.glyph {
		display: flex;
		align-items: center;
		justify-content: center;
		flex: none;
		width: 28px;
		height: 28px;
		color: var(--live);
		background: color-mix(in srgb, var(--live) 12%, transparent);
		border-radius: 99px;
	}

	.glyph.dim {
		color: var(--ink-dim);
		background: var(--raised);
	}

	.lines {
		display: flex;
		flex-direction: column;
		gap: 2px;
		min-width: 0;
		flex: 1;
	}

	.title {
		font-size: 12px;
		font-weight: 500;
		color: var(--ink);
	}

	.mono {
		font-family: var(--mono);
	}

	.sub {
		font-size: 11px;
		color: var(--ink-faint);
		overflow: hidden;
		text-overflow: ellipsis;
		white-space: nowrap;
	}
</style>
