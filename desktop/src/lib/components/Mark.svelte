<script lang="ts">
	// A blocked Q: one square, a square counter knocked out, and a stub entering
	// the counter from the bottom-right to make the tail.
	//
	// One path with fill-rule="evenodd" rather than stacked rects, so the
	// counter is a real hole. A knocked-out rect would have to match whatever
	// is behind it, and this sits on the header, the panel, and the tinted
	// tinted surfaces — several different colours.
	let {
		size = 22,
		muted = false
	}: {
		size?: number;
		muted?: boolean;
	} = $props();
</script>

<svg
	width={size}
	height={size}
	viewBox="0 0 24 24"
	xmlns="http://www.w3.org/2000/svg"
	role="img"
	aria-label="QueryFlow"
	class:muted
>
	<path d="M2 2H22V22H2Z M7 7H17V17H7Z M13 13H17V17H13Z" fill-rule="evenodd" />
</svg>

<style>
	svg {
		flex: none;
		display: block;
	}

	path {
		fill: var(--live);
	}

	.muted path {
		fill: var(--ink-dim);
	}
</style>
