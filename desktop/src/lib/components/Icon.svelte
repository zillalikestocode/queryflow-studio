<script lang="ts">
	import { HugeiconsIcon } from '@hugeicons/svelte';
	import type { IconSvgElement } from '@hugeicons/svelte';

	// One wrapper so stroke weight and sizing are decided once. HugeIcons
	// defaults to 1.5, which is heavy next to 11–13px UI text; 1.7 at these
	// sizes matches the type colour rather than shouting over it.
	let {
		icon,
		size = 'var(--icon)',
		strokeWidth = 1.7,
		color = 'currentColor',
		class: className = ''
	}: {
		icon: IconSvgElement;
		size?: string | number;
		strokeWidth?: number;
		color?: string;
		class?: string;
	} = $props();
</script>

<HugeiconsIcon {icon} {size} {strokeWidth} {color} class="hg {className}" />

<style>
	:global(svg.hg) {
		flex: none;
		display: block;
	}
</style>
