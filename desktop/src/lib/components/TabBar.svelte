<script lang="ts">
	import Icon from './Icon.svelte';
	import PlusIcon from 'phosphor-svelte/lib/PlusIcon';
	import XIcon from 'phosphor-svelte/lib/XIcon';
	import TableIcon from 'phosphor-svelte/lib/TableIcon';
	import CodeIcon from 'phosphor-svelte/lib/CodeIcon';
	import SidebarSimpleIcon from 'phosphor-svelte/lib/SidebarSimpleIcon';
	import type { Tab } from '$lib/tabs';

	let {
		tabs,
		activeId,
		onselect,
		onclose,
		onnew,
		sidebarOpen,
		ontogglesidebar
	}: {
		tabs: Tab[];
		activeId: string | null;
		onselect: (id: string) => void;
		onclose: (id: string) => void;
		onnew: () => void;
		sidebarOpen: boolean;
		ontogglesidebar: () => void;
	} = $props();
</script>

<div class="tabbar" data-tauri-drag-region>
	<button
		class="sidebar-toggle"
		onclick={ontogglesidebar}
		title={sidebarOpen ? 'Hide sidebar' : 'Show sidebar'}
		aria-label={sidebarOpen ? 'Hide sidebar' : 'Show sidebar'}
	>
		<!-- {sidebarOpen ? '⇤' : '⇥'} -->
    <Icon icon={SidebarSimpleIcon}/>
	</button>

	<div class="tabs">
		{#each tabs as tab (tab.id)}
			<div class="tab" class:active={tab.id === activeId}>
				<button class="pick" onclick={() => onselect(tab.id)} title={tab.source.join(' / ') || tab.title}>
					<Icon icon={tab.kind === 'table' ? TableIcon : CodeIcon} size="13" class="kind" />
					<span class="title">{tab.title}</span>
					{#if tab.running}<span class="busy"></span>{/if}
				</button>
				<button class="close" onclick={() => onclose(tab.id)} aria-label="Close {tab.title}">
					<Icon icon={XIcon} size="13" />
				</button>
			</div>
		{/each}
	</div>

	<button class="add" onclick={onnew} aria-label="New query" title="New query">
		<Icon icon={PlusIcon} size="15" />
	</button>
	<div class="drag" data-tauri-drag-region></div>
</div>

<style>
	.tabbar {
		display: flex;
		align-items: center;
		gap: 2px;
		height: var(--rail);
		flex: none;
		padding: 0 6px;
		background: var(--panel);
		border-bottom: 1px solid var(--rule);
		overflow: hidden;
	}

	.sidebar-toggle,
	.add {
		display: flex;
		align-items: center;
		justify-content: center;
		flex: none;
		width: 28px;
		height: 28px;
		font-size: 14px;
		color: var(--ink-faint);
		border-radius: var(--radius-sm);
		transition: color var(--tick), background var(--tick);
	}

	.add {
		font-size: 16px;
	}

	.sidebar-toggle:hover,
	.add:hover {
		color: var(--ink-bright);
		background: var(--raised);
	}

	.tabs {
		display: flex;
		align-items: center;
		gap: 2px;
		min-width: 0;
		overflow-x: auto;
		scrollbar-width: none;
	}

	.tabs::-webkit-scrollbar {
		display: none;
	}

	/* Tabs are inset chips, not full-height cells: the active one lifts to
	   the surface colour and the rest stay flat, which is enough contrast
	   without an underline. */
	.tab {
		position: relative;
		display: flex;
		align-items: center;
		flex: none;
		height: 28px;
		max-width: 220px;
		border-radius: var(--radius-sm);
		transition: background var(--tick);
	}

	.tab:hover {
		background: var(--raised);
	}

	.tab.active {
		background: var(--surface);
		box-shadow: inset 0 0 0 1px var(--rule);
	}

	.pick {
		display: flex;
		align-items: center;
		gap: 7px;
		min-width: 0;
		height: 100%;
		padding: 0 4px 0 10px;
		font-size: 12px;
		color: var(--ink-faint);
		transition: color var(--tick);
	}

	.tab.active .pick {
		color: var(--ink-bright);
	}

	.tab:hover .pick {
		color: var(--ink);
	}

	:global(svg.kind) {
		flex: none;
		font-size: 11px;
		color: var(--ink-faint);
	}

	.title {
		font-family: var(--mono);
		overflow: hidden;
		text-overflow: ellipsis;
		white-space: nowrap;
	}

	.busy {
		width: 5px;
		height: 5px;
		flex: none;
		background: var(--live);
		border-radius: 99px;
		animation: pulse 1s ease-in-out infinite;
	}

	@keyframes pulse {
		50% {
			opacity: 0.25;
		}
	}

	.close {
		display: flex;
		align-items: center;
		justify-content: center;
		width: 20px;
		height: 20px;
		margin-right: 4px;
		font-size: 15px;
		line-height: 1;
		color: transparent;
		border-radius: 4px;
		transition: color var(--tick), background var(--tick);
	}

	.tab:hover .close,
	.tab.active .close {
		color: var(--ink-faint);
	}

	.close:hover {
		color: var(--ink-bright);
		background: var(--rule-strong);
	}

	.drag {
		flex: 1;
		min-width: 0;
		align-self: stretch;
	}
</style>
