<script lang="ts">
	import Icon from './Icon.svelte';
	import BookmarkSimpleIcon from 'phosphor-svelte/lib/BookmarkSimpleIcon';
	import TrashIcon from 'phosphor-svelte/lib/TrashIcon';
	import TrayIcon from 'phosphor-svelte/lib/TrayIcon';
	import { daysAgo } from '$lib/format';
	import type { Profile } from '$lib/rpc';

	let {
		profiles,
		loading,
		busyId,
		onopen,
		onforget
	}: {
		profiles: Profile[];
		loading: boolean;
		busyId: string | null;
		onopen: (profile: Profile) => void;
		onforget: (profile: Profile) => void;
	} = $props();

	function target(profile: Profile): string {
		const { user, host, port, database } = profile.target;
		const where = port ? `${host}:${port}` : host;
		return `${user ? user + '@' : ''}${where}/${database}`;
	}

	function lastUsed(profile: Profile): string {
		if (!profile.lastUsedAt) return 'never opened';

		const days = Math.floor((Date.now() - Date.parse(profile.lastUsedAt)) / 86_400_000);
		return daysAgo(Math.max(0, days));
	}
</script>

<section class="panel">
	<div class="head">
		<span class="label">
			<Icon icon={BookmarkSimpleIcon} size="var(--icon-sm)" />
			<span class="eyebrow">Connections</span>
		</span>
		{#if profiles.length}<span class="count">{profiles.length}</span>{/if}
	</div>

	<div class="body">
		{#if loading}
			<p class="note">Reading saved connections…</p>
		{:else if profiles.length === 0}
			<p class="empty"><Icon icon={TrayIcon} size="22" /></p>
			<p class="note">No saved connections yet. Enter a connection string above, then choose Save.</p>
		{:else}
			{#each profiles as profile (profile.id)}
				<div class="entry">
					<button class="open" onclick={() => onopen(profile)} disabled={busyId !== null}>
						<span class="name">
							<Icon icon={BookmarkSimpleIcon} size="var(--icon-sm)" class="saved" />
							<span class="text" title={profile.name}>{profile.name}</span>
						</span>
						<span class="target">{target(profile)}</span>
						<span class="used">{busyId === profile.id ? 'Opening…' : lastUsed(profile)}</span>
					</button>
					<button class="forget" onclick={() => onforget(profile)} title="Forget this connection" aria-label="Forget this connection">
						<Icon icon={TrashIcon} size="13" />
					</button>
				</div>
			{/each}
		{/if}
	</div>
</section>

<style>
	.panel {
		display: flex;
		flex-direction: column;
		flex: 1;
		min-height: 0;
		overflow: hidden;
	}

	.head {
		display: flex;
		align-items: center;
		justify-content: space-between;
		gap: 8px;
		height: 32px;
		flex: none;
		padding: 0 12px 0 14px;
		border-bottom: 1px solid var(--rule);
	}

	.label {
		display: flex;
		align-items: center;
		gap: 8px;
		min-width: 0;
		color: var(--ink-dim);
	}

	.count {
		color: var(--ink-faint);
		font-variant-numeric: tabular-nums;
	}

	.body {
		flex: 1;
		overflow-y: auto;
	}

	.empty {
		margin: 0;
		padding: 22px 14px 0;
		display: flex;
		justify-content: center;
		color: var(--ink-faint);
		opacity: 0.55;
	}

	.note {
		margin: 0;
		padding: 16px 14px;
		font-family: var(--sans);
		font-size: 13px;
		line-height: 1.6;
		color: var(--ink-faint);
	}

	.entry {
		position: relative;
		padding: 2px 0;
	}

	.open :global(svg.saved) {
		flex: none;
		color: var(--ink-faint);
	}

	.open {
		display: block;
		padding: 8px 10px;
		text-align: left;
		margin: 0 6px;
		width: calc(100% - 12px);
		border-radius: var(--radius-sm);
		transition: background var(--tick);
	}

	.open:hover:not(:disabled) {
		background: var(--raised);
	}

	.open:disabled {
		cursor: default;
	}

	.name {
		display: flex;
		align-items: center;
		gap: 6px;
		color: var(--ink-bright);
	}

	/* Ellipsis needs its own box: a flex container clips its text instead. */
	.text {
		min-width: 0;
		white-space: nowrap;
		overflow: hidden;
		text-overflow: ellipsis;
	}

	.target {
		font-family: var(--mono);
		display: block;
		font-size: 12px;
		color: var(--ink-dim);
		white-space: nowrap;
		overflow: hidden;
		text-overflow: ellipsis;
	}

	.used {
		display: block;
		margin-top: 2px;
		font-size: 11px;
		color: var(--ink-faint);
		min-width: 0;
		overflow: hidden;
		text-overflow: ellipsis;
		white-space: nowrap;
	}

	.forget {
		position: absolute;
		top: 8px;
		right: 10px;
		padding: 2px 7px;
		font-size: 11px;
		color: var(--ink-faint);
		background: var(--raised);
		border-radius: var(--radius-sm);
		opacity: 0;
		transition: opacity var(--tick), color var(--tick);
	}

	.entry:hover .forget,
	.forget:focus-visible {
		opacity: 1;
	}

	.forget:hover {
		color: var(--alert);
		border-color: var(--alert);
	}
</style>
