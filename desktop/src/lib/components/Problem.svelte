<script lang="ts">
	import Icon from './Icon.svelte';
	import { SparklesIcon } from '@hugeicons/core-free-icons';
	import type { RpcError } from '$lib/rpc';

	// One place turns a cloud error into words. The two codes that a plan
	// change fixes become an invitation; everything else is a plain message.
	let {
		error,
		onupgrade
	}: {
		error: RpcError;
		onupgrade?: () => void;
	} = $props();

	let upsell = $derived(error.code === 'quota_exhausted' || error.code === 'tier_too_low');

	let title = $derived(
		error.code === 'quota_exhausted' ? "You've used this month's AI prompts" : 'This needs a higher plan'
	);

	let body = $derived(
		error.code === 'quota_exhausted'
			? 'Free includes 15 a month. Pro raises that to 500 and adds sample rows to Ask.'
			: error.message
	);
</script>

{#if upsell && onupgrade}
	<div class="upsell" role="status">
		<span class="glyph"><Icon icon={SparklesIcon} size="15" /></span>
		<div class="text">
			<strong>{title}</strong>
			<span>{body}</span>
		</div>
		<button class="btn primary sm" onclick={onupgrade}>See plans</button>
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
