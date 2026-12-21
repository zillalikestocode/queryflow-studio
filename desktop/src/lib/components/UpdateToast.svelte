<script lang="ts">
	import { updater, installAndRestart } from '$lib/updater.svelte';

	// Only the "ready" moment earns an interruption. Checking and downloading
	// are silent; an error on the automatic check is a console line, not a
	// toast — the user did not ask for anything.
	let show = $derived(
		(updater.state === 'ready' || updater.state === 'installing') && !updater.dismissed
	);
</script>

{#if show}
	<div class="toast" role="status" aria-live="polite">
		<span class="lines">
			<span class="title">Update ready</span>
			<span class="detail">QueryFlow Studio {updater.version} is downloaded. Restart to install it.</span>
		</span>
		<span class="actions">
			<button class="btn sm" onclick={() => (updater.dismissed = true)} disabled={updater.state === 'installing'}>
				Later
			</button>
			<button class="btn primary sm" onclick={installAndRestart} disabled={updater.state === 'installing'}>
				{updater.state === 'installing' ? 'Restarting…' : 'Restart now'}
			</button>
		</span>
	</div>
{/if}

<style>
	.toast {
		position: fixed;
		right: 16px;
		bottom: 16px;
		z-index: 40;
		display: flex;
		align-items: center;
		gap: 14px;
		width: min(400px, calc(100vw - 32px));
		padding: 12px 12px 12px 14px;
		background: var(--panel);
		border: 1px solid var(--rule-strong);
		border-radius: var(--radius);
		box-shadow: var(--shadow-pop);
		transform-origin: bottom right;
		transition: opacity 200ms var(--ease-out), scale 200ms var(--ease-out);
	}

	@starting-style {
		.toast {
			opacity: 0;
			scale: 0.97;
		}
	}

	.lines {
		display: flex;
		flex-direction: column;
		gap: 2px;
		flex: 1;
		min-width: 0;
	}

	.title {
		font-size: 12.5px;
		font-weight: 600;
		color: var(--ink-bright);
	}

	.detail {
		font-size: 11.5px;
		line-height: 1.45;
		color: var(--ink-dim);
	}

	.actions {
		display: flex;
		gap: 6px;
		flex: none;
	}
</style>
