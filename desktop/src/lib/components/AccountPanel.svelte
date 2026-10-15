<script lang="ts">
	import Icon from './Icon.svelte';
	import { UserCircleIcon, Logout, SparklesIcon, Settings01Icon } from '@hugeicons/core-free-icons';
	import type { AccountStatus } from '$lib/rpc';

	let {
		status,
		busy,
		onopen,
		onsignout,
		onupgrade,
		onmanage
	}: {
		status: AccountStatus | null;
		busy: string | null;
		onopen: () => void;
		onsignout: () => void;
		onupgrade: () => void;
		onmanage: () => void;
	} = $props();

	let signedIn = $derived(status?.signedIn === true);
	let offline = $derived(status?.offline === true);
	let entitlement = $derived(status?.entitlement);
	let tier = $derived(entitlement?.tier ?? 'free');
	let unlimited = $derived((entitlement?.promptLimit ?? 0) < 0);

	// A meter reads faster than a number when the question is "how much is
	// left". Only meaningful on a bounded plan.
	let used = $derived(
		entitlement && entitlement.promptLimit > 0
			? Math.min(100, Math.round((entitlement.promptCount / entitlement.promptLimit) * 100))
			: 0
	);

	// Free is the only tier with an obvious next step in-app; team and
	// enterprise are a conversation, not a button.
	let canUpgrade = $derived(tier === 'free' || tier === 'pro');
	let low = $derived(!unlimited && used >= 80);

	function label(t: string): string {
		return t.charAt(0).toUpperCase() + t.slice(1);
	}

	// The sign-out button sits next to Upgrade and is a one-click action with
	// no undo, so a misclick gets a chance to back out.
	let confirming = $state(false);

	function confirm() {
		confirming = false;
		onsignout();
	}
</script>

<svelte:window
	onkeydown={(e) => {
		if (e.key === 'Escape' && confirming) confirming = false;
	}}
/>

<section class="account" data-tour="account">
	{#if signedIn && status}
		<div class="row">
			<button class="identity" onclick={onmanage} title="Account and plan">
				<span class="avatar"><Icon icon={UserCircleIcon} size="17" /></span>
				<span class="lines">
				<span class="email" title={status.user?.email}>{status.user?.email ?? 'Signed in'}</span>
				<span class="plan">
					<span class="tier">{label(tier)}</span>
					{#if unlimited}
						<span class="left">unlimited</span>
					{:else if entitlement}
						<span class="left" title="AI prompts left today">{status.remaining}/{entitlement.promptLimit} today</span>
					{/if}
					{#if offline}
						<span class="offline" title="The AI service is unreachable — showing your last known status">offline</span>
					{/if}
				</span>
			</span>
			</button>
			{#if tier === 'free'}
				<button class="btn primary sm" onclick={onupgrade}>Upgrade</button>
			{/if}
			<button class="icon-btn" onclick={() => (confirming = true)} disabled={busy === 'signout'} title="Sign out" aria-label="Sign out">
				<Icon icon={Logout} size="20" />
			</button>
		</div>

		{#if !unlimited && entitlement}
			<div class="meter" aria-hidden="true">
				<span style:width="{used}%" class:low></span>
			</div>
			{#if low && canUpgrade}
				<button class="nudge" onclick={onupgrade}>
					{status.remaining === 0 ? 'No prompts left today' : 'Running low'} — see plans
				</button>
			{/if}
		{/if}
	{:else}
		<div class="row">
			<button class="signin" onclick={onopen}>
				<span class="avatar dim"><Icon icon={UserCircleIcon} size="17" /></span>
				<span class="lines">
					<span class="email">Sign in</span>
					<span class="plan"><Icon icon={SparklesIcon} size="11" /> Unlock the AI features</span>
				</span>
			</button>
			<!-- Version and updates live in the account dialog, and they are not
			     an account feature — so the door stays open when signed out. -->
			<button class="icon-btn plain" onclick={onmanage} title="About and updates" aria-label="About and updates">
				<Icon icon={Settings01Icon} size="18" />
			</button>
		</div>
	{/if}
</section>

{#if confirming}
	<button class="scrim" aria-label="Cancel" onclick={() => (confirming = false)}></button>
	<div class="dialog" role="alertdialog" aria-modal="true" aria-labelledby="signout-title">
		<h2 id="signout-title">Sign out of QueryFlow?</h2>
		<p>
			AI features stay locked until you sign in again. Your connections and query history stay on
			this machine.
		</p>
		<div class="actions">
			<!-- svelte-ignore a11y_autofocus — cancel is the safe default, so it takes focus -->
			<button class="btn" autofocus onclick={() => (confirming = false)}>Cancel</button>
			<button class="btn danger" onclick={confirm}>Sign out</button>
		</div>
	</div>
{/if}

<style>
	.account {
		flex: none;
		padding: 8px;
		border-top: 1px solid var(--rule);
	}

	.row,
	.signin {
		display: flex;
		align-items: center;
		gap: 10px;
		width: 100%;
		padding: 6px 6px 6px 8px;
		text-align: left;
		border-radius: var(--radius-sm);
	}

	.row .signin {
		flex: 1;
		min-width: 0;
		margin: -4px -6px -4px -6px;
		width: auto;
		padding: 4px 6px;
	}

	.signin:hover {
		background: var(--raised);
	}

	/* The identity is the door to the account dialog; it reads as text until
	   hovered so the row does not look like two buttons side by side. */
	.identity {
		display: flex;
		align-items: center;
		gap: 10px;
		flex: 1;
		min-width: 0;
		margin: -4px -6px -4px -6px;
		padding: 4px 6px;
		text-align: left;
		border-radius: var(--radius-sm);
	}

	.identity:hover {
		background: var(--raised);
	}

	.avatar {
		display: flex;
		align-items: center;
		justify-content: center;
		flex: none;
		width: 28px;
		height: 28px;
		color: var(--live);
		background: color-mix(in srgb, var(--live) 12%, transparent);
		border-radius: 99px;
	}

	.avatar.dim {
		color: var(--ink-dim);
		background: var(--raised);
	}

	.lines {
		display: flex;
		flex-direction: column;
		gap: 2px;
		min-width: 0;
		flex: 1;
	}

	.email {
		font-size: 12px;
		font-weight: 500;
		color: var(--ink);
		overflow: hidden;
		text-overflow: ellipsis;
		white-space: nowrap;
	}

	.plan {
		display: flex;
		align-items: center;
		gap: 6px;
		min-width: 0;
		font-size: 11px;
		color: var(--ink-faint);
	}

	.tier {
		flex: none;
		padding: 0 6px;
		font-size: 10.5px;
		font-weight: 500;
		line-height: 16px;
		color: var(--info);
		background: color-mix(in srgb, var(--info) 14%, transparent);
		border-radius: 99px;
	}

	.left {
		min-width: 0;
		overflow: hidden;
		text-overflow: ellipsis;
		white-space: nowrap;
	}

	/* Informational, not an alert: offline is expected and harmless for
	   everything but AI, so it reads as muted text, not a warning colour. */
	.offline {
		flex: none;
		font-size: 10px;
		font-style: italic;
		color: var(--ink-faint);
	}

	.icon-btn {
		display: flex;
		align-items: center;
		justify-content: center;
		flex: none;
		width: 32px;
		height: 32px;
		color: var(--ink-faint);
		border-radius: var(--radius-sm);
	}

	.icon-btn:hover:not(:disabled) {
		color: var(--alert);
		background: color-mix(in srgb, var(--alert) 12%, transparent);
	}

	/* Sign-out is the destructive one and earns the red hover; the settings
	   door is neutral. */
	.icon-btn.plain:hover:not(:disabled) {
		color: var(--ink-bright);
		background: var(--raised);
	}

	.meter {
		height: 3px;
		margin: 6px 8px 0;
		background: var(--rule);
		border-radius: 99px;
		overflow: hidden;
	}

	.meter span {
		display: block;
		height: 100%;
		background: var(--live);
		border-radius: 99px;
		transition: width var(--tick);
	}

	/* Amber past 80%, so running low is legible before it is exhausted. */
	.meter span.low {
		background: var(--caution);
	}

	.nudge {
		display: block;
		width: 100%;
		margin-top: 6px;
		padding: 3px 8px;
		font-size: 11px;
		text-align: left;
		color: var(--caution);
		border-radius: var(--radius-sm);
	}

	.nudge:hover {
		background: color-mix(in srgb, var(--caution) 10%, transparent);
	}

	.scrim {
		position: fixed;
		inset: 0;
		z-index: 50;
		cursor: default;
		background: rgb(9 9 11 / 62%);
	}

	.dialog {
		position: fixed;
		top: 50%;
		left: 50%;
		transform: translate(-50%, -50%);
		z-index: 51;
		width: min(380px, calc(100vw - 48px));
		padding: 22px 22px 20px;
		background: var(--panel);
		border: 1px solid var(--rule);
		border-radius: var(--radius-lg);
		box-shadow: var(--shadow-modal);
	}

	.dialog h2 {
		margin: 0;
		font-size: 15px;
		font-weight: 600;
		letter-spacing: -0.01em;
		color: var(--ink-bright);
	}

	.dialog p {
		margin: 6px 0 18px;
		font-size: 12.5px;
		line-height: 1.6;
		color: var(--ink-dim);
	}

	.actions {
		display: flex;
		justify-content: flex-end;
		gap: 8px;
	}

	/* Same red as the icon's hover state, so the button confirms the thing
	   the user was already pointing at. */
	.btn.danger {
		color: var(--alert);
		border-color: color-mix(in srgb, var(--alert) 40%, transparent);
	}

	.btn.danger:hover:not(:disabled) {
		color: #fff;
		background: var(--alert);
		border-color: var(--alert);
	}
</style>
