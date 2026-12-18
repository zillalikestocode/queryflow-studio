<script lang="ts">
	import Icon from './Icon.svelte';
	import { Key01Icon } from '@hugeicons/core-free-icons';
	import type { RpcError } from '$lib/rpc';

	// One place turns an AI error into words. The codes that a settings change
	// fixes become an invitation to open Settings; everything else is a plain
	// message.
	let {
		error,
		onopensettings
	}: {
		error: RpcError;
		onopensettings?: () => void;
	} = $props();

	const fixable: Record<string, string> = {
		ai_not_configured: 'Set up an AI provider',
		ai_key_invalid: 'Your API key was rejected',
		ai_model_unsupported: "This model can't return structured answers"
	};

	let title = $derived(fixable[error.code]);
</script>

{#if title && onopensettings}
	<div class="upsell" role="status">
		<span class="glyph"><Icon icon={Key01Icon} size="15" /></span>
		<div class="text">
			<strong>{title}</strong>
			<span>{error.code === 'ai_not_configured' ? 'Add your OpenAI or OpenRouter key in Settings.' : error.message}</span>
		</div>
		<button class="btn primary sm" onclick={onopensettings}>Open settings</button>
	</div>
{:else}
	<p class="problem" role="alert">{error.message}</p>
{/if}

<style>
	.upsell {
		display: flex;
		align-items: center;
		gap: 12px;
		padding: 11px 12px;
		background: color-mix(in srgb, var(--live) 5%, var(--surface));
		border: 1px solid color-mix(in srgb, var(--live) 30%, transparent);
		border-radius: var(--radius);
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

	.text {
		display: flex;
		flex-direction: column;
		gap: 2px;
		flex: 1;
		min-width: 0;
		font-size: 12px;
		line-height: 1.45;
		color: var(--ink-dim);
	}

	.text strong {
		font-weight: 600;
		color: var(--ink-bright);
	}

	.upsell .btn {
		flex: none;
	}

	.problem {
		margin: 0;
		padding: 9px 12px;
		font-size: 12px;
		line-height: 1.5;
		color: var(--alert);
		background: color-mix(in srgb, var(--alert) 9%, transparent);
		border: 1px solid color-mix(in srgb, var(--alert) 30%, transparent);
		border-radius: var(--radius-sm);
	}
</style>
