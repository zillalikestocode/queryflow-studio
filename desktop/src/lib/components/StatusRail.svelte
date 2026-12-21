<script lang="ts">
	import Icon from './Icon.svelte';
	import WarningIcon from 'phosphor-svelte/lib/WarningIcon';
	import CircleNotchIcon from 'phosphor-svelte/lib/CircleNotchIcon';
	import { duration, rowCount } from '$lib/format';
	import type { ResultSet, RpcError } from '$lib/rpc';

	let {
		result,
		error,
		running,
		connected
	}: {
		result: ResultSet | null;
		error: RpcError | null;
		running: boolean;
		connected: boolean;
	} = $props();

</script>

<footer class:running>
	<span class="slot">
		{#if running}
			<Icon icon={CircleNotchIcon} size="12" class="spin" />
			Executing
		{:else if error}
			<Icon icon={WarningIcon} size="12" />
			<span class="fail">{error.code}</span>
		{:else if result}
			<span class="pip on"></span>
			{rowCount(result.rows.length)}
		{:else if connected}
			<span class="pip on"></span>
			Ready
		{:else}
			<span class="pip"></span>
			Not connected
		{/if}
	</span>

	{#if result && !error && !running}
		<span class="slot dim">{duration(result.durationMs)}</span>
		{#if result.rowsAffected >= 0}
			<span class="slot dim">{result.rowsAffected.toLocaleString()} affected</span>
		{/if}
	{/if}

	<span class="spacer"></span>

	{#if result && !error && !running}
		{#if result.statements > 1}
			<span class="slot dim">{result.statements} statements · showing the last</span>
		{/if}
		{#if result.truncated}
			<span class="slot warn">Truncated at {result.rows.length.toLocaleString()}</span>
		{/if}
	{/if}
</footer>

<style>
	footer {
		position: relative;
		display: flex;
		align-items: center;
		height: 26px;
		flex: none;
		padding: 0 14px;
		font-family: var(--mono);
		font-size: 12px;
		color: var(--ink-dim);
		background: var(--panel);
		border-top: 1px solid var(--rule);
	}

	footer.running::before {
		content: '';
		position: absolute;
		inset: -1px 0 auto;
		height: 1px;
		background: var(--live);
		transform-origin: left;
		animation: sweep 1.1s linear infinite;
	}

	/* Transform only, so the line keeps moving while a large result renders. */
	@keyframes sweep {
		0% {
			transform: translateX(0) scaleX(0);
		}
		50% {
			transform: translateX(50%) scaleX(0.34);
		}
		100% {
			transform: translateX(100%) scaleX(0);
		}
	}

	.slot {
		padding-right: 20px;
		white-space: nowrap;
	}

	.dim {
		color: var(--ink-faint);
	}

	.fail {
		color: var(--alert);
	}

	.warn {
		padding-right: 0;
		color: var(--caution);
	}

	.spacer {
		flex: 1;
	}

	.slot {
		display: flex;
		align-items: center;
		gap: 7px;
	}

	/* A pip carries connection state at a glance; the word beside it is the
	   detail, not the signal. */
	.pip {
		width: 6px;
		height: 6px;
		flex: none;
		background: var(--ink-faint);
		border-radius: 99px;
	}

	.pip.on {
		background: var(--live);
		box-shadow: 0 0 0 2px color-mix(in srgb, var(--live) 18%, transparent);
	}

	@keyframes turn {
		to {
			transform: rotate(360deg);
		}
	}

	.slot :global(svg.spin) {
		animation: turn 900ms linear infinite;
	}

	@media (prefers-reduced-motion: reduce) {
		.slot :global(svg.spin) {
			animation: none;
		}
	}
</style>