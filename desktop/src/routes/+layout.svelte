<script lang="ts">
	import '../app.css';
	import { onMount } from 'svelte';
	import { usingFixtures } from '$lib/rpc';

	let { children } = $props();

	onMount(() => {
		const mac = navigator.userAgent.includes('Macintosh');
		if (mac && !usingFixtures) {
			document.documentElement.dataset.trafficLights = 'true';
		}
	});
</script>

{@render children()}

{#if import.meta.env.DEV && usingFixtures}
	{#await import('$lib/components/FixtureToggle.svelte') then { default: FixtureToggle }}
		<FixtureToggle />
	{/await}
{/if}
