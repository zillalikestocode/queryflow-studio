<script lang="ts">
	import type { Component } from 'svelte';
	import type { IconComponentProps } from 'phosphor-svelte';

	// One wrapper so weight and sizing are decided once. Every icon in the app
	// sits beside a label or inside a labelled button, so the SVG is hidden from
	// assistive tech here rather than at each call site (Phosphor's own default
	// is role="img" with no name, which reads out as an unlabelled image).
	let {
		icon: Glyph,
		size = 'var(--icon)',
		weight = 'regular',
		class: className = ''
	}: {
		icon: Component<IconComponentProps>;
		size?: string | number;
		weight?: IconComponentProps['weight'];
		class?: string;
	} = $props();
</script>

<Glyph {size} {weight} role={undefined} aria-hidden="true" class="ph {className}" />

<style>
	:global(svg.ph) {
		flex: none;
		display: block;
	}
</style>
