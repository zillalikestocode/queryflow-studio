<script lang="ts">
	import Icon from './Icon.svelte';
	import WarningIcon from 'phosphor-svelte/lib/WarningIcon';
	import type { RpcError } from '$lib/rpc';

	let {
		notice,
		ondismiss
	}: {
		notice: { title: string; error: RpcError } | null;
		ondismiss: () => void;
	} = $props();
</script>

<svelte:window
	onkeydown={(e) => {
		if (e.key === 'Escape' && notice) ondismiss();
	}}
/>

{#if notice}
	<button class="scrim" aria-label="Dismiss" onclick={ondismiss}></button>

	<!-- svelte-ignore a11y_no_noninteractive_element_interactions -->
	<div class="notice" role="alertdialog" aria-label={notice.title} tabindex="-1">
		<div class="head">
			<span class="crest"><Icon icon={WarningIcon} size="16" /></span>
			<span class="code">{notice.error.code}</span>
			<span class="title">{notice.title}</span>
		</div>

		<p class="message">{notice.error.message}</p>

		{#if notice.error.details}
			<dl>
				{#each Object.entries(notice.error.details) as [key, value] (key)}
					<div><dt>{key}</dt><dd>{Array.isArray(value) ? value.join(', ') : value}</dd></div>
				{/each}
			</dl>
		{/if}

		<div class="foot">
			<button class="ok" onclick={ondismiss}>Close</button>
		</div>
	</div>
{/if}

<style>
	.scrim {
		position: fixed;
		inset: 0;
		z-index: 40;
		cursor: default;
		background: rgb(0 0 0 / 45%);
	}

	.notice {
		position: fixed;
		top: 22%;
		left: 50%;
		transform: translateX(-50%);
		z-index: 41;
		width: min(520px, calc(100vw - 48px));
		background: var(--panel);
		border: 1px solid var(--rule);
		border-radius: var(--radius-lg);
		box-shadow: var(--shadow-modal);
		overflow: hidden;
	}

	.head {
		display: flex;
		align-items: center;
		gap: 10px;
		padding: 16px 18px 0;
	}

	.crest {
		display: flex;
		align-items: center;
		justify-content: center;
		flex: none;
		width: 28px;
		height: 28px;
		color: var(--alert);
		background: color-mix(in srgb, var(--alert) 12%, transparent);
		border-radius: 99px;
	}

	.code {
		font-family: var(--mono);
		font-size: 11px;
		font-weight: 500;
		color: var(--alert);
	}

	.title {
		font-size: 13px;
		color: var(--ink-bright);
	}

	.message {
		margin: 8px 0 0;
		padding: 0 18px;
		font-family: var(--mono);
		font-size: 12px;
		line-height: 1.6;
		color: var(--ink);
		overflow-wrap: anywhere;
	}

	dl {
		display: flex;
		flex-wrap: wrap;
		gap: 4px 22px;
		margin: 12px 0 0;
		padding: 0 18px;
		font-family: var(--mono);
		font-size: 11px;
	}

	dl div {
		display: flex;
		gap: 7px;
	}

	dt {
		color: var(--ink-faint);
	}

	dd {
		margin: 0;
		color: var(--ink-dim);
	}

	.foot {
		display: flex;
		justify-content: flex-end;
		margin-top: 16px;
		padding: 10px 14px;
		background: var(--surface);
		border-top: 1px solid var(--rule);
	}

	.ok {
		height: 28px;
		padding: 0 14px;
		font-size: 12px;
		font-weight: 500;
		color: var(--ink);
		background: var(--raised);
		border: 1px solid var(--rule);
		border-radius: var(--radius-sm);
	}

	.ok:hover {
		color: var(--ink-bright);
		border-color: var(--rule-strong);
	}
</style>
