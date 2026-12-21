<script lang="ts">
	import { DATA_MODES, dataMode } from '$lib/fixtures-worst';

	// Dev-only chrome for the browser preview, not part of the product. Plain
	// links, so the choice lives in the URL and survives a reload.
	const labels = { demo: 'Demo data', worst: 'Worst case', empty: 'Empty', one: 'One', huge: '1,000 rows' };
	const current = dataMode();
</script>

<nav aria-label="Preview data">
	{#each DATA_MODES as mode (mode)}
		<a href="?data={mode}" data-sveltekit-reload aria-current={mode === current ? 'true' : undefined}>{labels[mode]}</a>
	{/each}
</nav>

<style>
	nav {
		position: fixed;
		bottom: 6px;
		left: 50%;
		z-index: 100;
		display: flex;
		padding: 2px;
		font: 11px system-ui;
		background: #8a8a8f;
		border-radius: 99px;
		transform: translateX(-50%);
	}

	a {
		padding: 2px 9px;
		color: #111;
		white-space: nowrap;
		text-decoration: none;
		border-radius: 99px;
	}

	a[aria-current] {
		background: #fff;
	}
</style>
