<script lang="ts">
	import Icon from './Icon.svelte';
	import { Cancel01Icon, Loading03Icon } from '@hugeicons/core-free-icons';
	import type { AccountStatus, RpcError } from '$lib/rpc';
	import { updater, checkForUpdate, installAndRestart, loadVersion } from '$lib/updater.svelte';

	let {
		open,
		status,
		busy,
		problem,
		onupgrade,
		oncancel,
		onsignin,
		onclose
	}: {
		open: boolean;
		status: AccountStatus | null;
		/** 'cancel' while the cancel request is in flight. */
		busy: string | null;
		problem: RpcError | null;
		onupgrade: () => void;
		oncancel: () => void;
		onsignin: () => void;
		onclose: () => void;
	} = $props();

	let entitlement = $derived(status?.entitlement);
	let tier = $derived(entitlement?.tier ?? 'free');
	let unlimited = $derived((entitlement?.promptLimit ?? 0) < 0);
	let cancelled = $derived(entitlement?.status === 'cancelled');
	let ends = $derived(entitlement?.expiresAt ? new Date(entitlement.expiresAt) : null);
	let used = $derived(
		entitlement && entitlement.promptLimit > 0
			? Math.min(100, Math.round((entitlement.promptCount / entitlement.promptLimit) * 100))
			: 0
	);

	// Enterprise is a contract, not a subscription — there is nothing in-app to
	// cancel, and changing it is a conversation.
	let paid = $derived(tier === 'pro' || tier === 'team');

	const longDate = new Intl.DateTimeFormat(undefined, { dateStyle: 'long' });

	function label(t: string): string {
		return t.charAt(0).toUpperCase() + t.slice(1);
	}

	let confirming = $state(false);

	function confirmCancel() {
		confirming = false;
		oncancel();
	}

	$effect(() => {
		if (open) loadVersion();
	});
</script>

<svelte:window
	onkeydown={(e) => {
		if (e.key !== 'Escape' || !open) return;
		if (confirming) confirming = false;
		else if (!busy) onclose();
	}}
/>

{#if open}
	<button class="scrim" aria-label="Close" onclick={() => !busy && onclose()}></button>

	<!-- svelte-ignore a11y_no_noninteractive_element_interactions -->
	<div class="dialog" role="dialog" aria-modal="true" aria-label="Account" tabindex="-1">
		<button class="dismiss" onclick={onclose} disabled={!!busy} aria-label="Close">
			<Icon icon={Cancel01Icon} size="16" />
		</button>

		<h2>Account</h2>

		{#if !status?.signedIn}
			<section>
				<p class="plan-line">
					You're not signed in. Everything except the AI features works without an account;
					sign in to use those and to see your plan.
				</p>
				<div class="actions">
					<button class="btn primary" onclick={onsignin}>Sign in</button>
				</div>
			</section>
		{:else}
		<section>
			<div class="who">
				<span class="avatar">{(status?.user?.email ?? '?').charAt(0).toUpperCase()}</span>
				<span class="lines">
					{#if status?.user?.displayName}
						<span class="name">{status.user.displayName}</span>
					{/if}
					<span class="email">{status?.user?.email}</span>
				</span>
			</div>
		</section>

		<section>
			<div class="plan-head">
				<span class="plan-name">{label(tier)}</span>
				{#if cancelled}
					<span class="tag caution">Cancelled</span>
				{:else if status?.offline}
					<span class="tag">Last known</span>
				{/if}
			</div>

			<p class="plan-line">
				{#if unlimited}
					Unlimited AI prompts.
				{:else if entitlement}
					{status?.remaining} of {entitlement.promptLimit} AI prompts left today.
				{/if}
				{#if cancelled && ends}
					You keep {label(tier)} until {longDate.format(ends)}, then move to Free.
				{:else if paid && ends}
					Paid through {longDate.format(ends)}.
				{:else if paid}
					Renews automatically.
				{/if}
			</p>

			{#if !unlimited && entitlement}
				<div class="meter" aria-hidden="true">
					<span style:width="{used}%" class:low={used >= 80}></span>
				</div>
			{/if}

			{#if problem}
				<p class="problem">{problem.message}</p>
			{/if}

			<div class="actions">
				{#if tier === 'free'}
					<button class="btn primary" onclick={onupgrade}>See plans</button>
				{:else if tier === 'enterprise'}
					<a class="btn" href="mailto:hello@queryflow.studio?subject=Enterprise%20plan">Talk to us</a>
				{:else if cancelled}
					<button class="btn primary" onclick={onupgrade}>Choose a plan</button>
				{:else}
					<button class="btn" onclick={onupgrade}>Change plan</button>
					<button class="btn quiet" onclick={() => (confirming = true)} disabled={busy === 'cancel'}>
						{busy === 'cancel' ? 'Cancelling…' : 'Cancel subscription'}
					</button>
				{/if}
			</div>
		</section>
		{/if}

		<section>
			<div class="about">
				<span class="lines">
					<span class="name">QueryFlow Studio</span>
					<span class="version">{updater.inApp ? updater.current || '…' : 'browser preview'}</span>
				</span>

				{#if !updater.inApp}
					<span class="muted">Updates are checked from the desktop app.</span>
				{:else if updater.state === 'ready' || updater.state === 'installing'}
					<button class="btn primary" onclick={installAndRestart} disabled={updater.state === 'installing'}>
						{updater.state === 'installing' ? 'Restarting…' : `Restart to install ${updater.version}`}
					</button>
				{:else if updater.state === 'downloading'}
					<span class="muted spin-row">
						<span class="spin"><Icon icon={Loading03Icon} size="14" /></span>
						{updater.progress ? `Downloading ${updater.version} · ${updater.progress}%` : `Downloading ${updater.version}…`}
					</span>
				{:else}
					<button class="btn" onclick={() => checkForUpdate()} disabled={updater.state === 'checking'}>
						{updater.state === 'checking' ? 'Checking…' : 'Check for updates'}
					</button>
				{/if}
			</div>
			{#if updater.state === 'none'}
				<p class="muted">You're on the latest version.</p>
			{:else if updater.state === 'error'}
				<p class="problem">Could not update. {updater.error}</p>
			{/if}
		</section>
	</div>

	{#if confirming}
		<button class="scrim over" aria-label="Keep subscription" onclick={() => (confirming = false)}></button>
		<div class="confirm" role="alertdialog" aria-modal="true" aria-labelledby="cancel-title">
			<h2 id="cancel-title">Cancel your {label(tier)} subscription?</h2>
			<p>
				You keep {label(tier)} until the end of the period you've paid for, then move to Free. Nothing
				on this machine changes — your connections and history stay.
			</p>
			<div class="actions">
				<!-- svelte-ignore a11y_autofocus — keeping the plan is the safe default, so it takes focus -->
				<button class="btn" autofocus onclick={() => (confirming = false)}>Keep subscription</button>
				<button class="btn danger" onclick={confirmCancel}>Cancel subscription</button>
			</div>
		</div>
	{/if}
{/if}

<style>
	.scrim {
		position: fixed;
		inset: 0;
		z-index: 50;
		cursor: default;
		background: rgb(9 9 11 / 62%);
	}

	.scrim.over {
		z-index: 52;
		background: rgb(9 9 11 / 40%);
	}

	.dialog,
	.confirm {
		position: fixed;
		top: 50%;
		left: 50%;
		transform: translate(-50%, -50%);
		background: var(--panel);
		border: 1px solid var(--rule);
		border-radius: var(--radius-lg);
		box-shadow: var(--shadow-modal);
	}

	.dialog {
		z-index: 51;
		width: min(440px, calc(100vw - 48px));
		max-height: calc(100vh - 48px);
		overflow: auto;
		padding: 24px 26px 8px;
	}

	.confirm {
		z-index: 53;
		width: min(380px, calc(100vw - 48px));
		padding: 22px 22px 20px;
	}

	.dismiss {
		position: absolute;
		top: 10px;
		right: 10px;
		display: flex;
		align-items: center;
		justify-content: center;
		width: 30px;
		height: 30px;
		color: var(--ink-faint);
		border-radius: var(--radius-sm);
	}

	.dismiss:hover:not(:disabled) {
		color: var(--ink-bright);
		background: var(--raised);
	}

	h2 {
		margin: 0;
		font-size: 18px;
		font-weight: 600;
		letter-spacing: -0.01em;
		color: var(--ink-bright);
	}

	.confirm h2 {
		font-size: 15px;
	}

	.confirm p {
		margin: 6px 0 18px;
		font-size: 12.5px;
		line-height: 1.6;
		color: var(--ink-dim);
	}

	/* Sections are separated by a rule, not boxed: the rule says "next
	   topic" and nothing more, which is all the content needs. */
	section {
		padding: 18px 0;
		border-top: 1px solid var(--rule);
	}

	section:first-of-type {
		margin-top: 16px;
		border-top: 0;
		padding-top: 0;
	}

	.who,
	.about {
		display: flex;
		align-items: center;
		gap: 12px;
	}

	.about {
		justify-content: space-between;
	}

	.avatar {
		display: flex;
		align-items: center;
		justify-content: center;
		flex: none;
		width: 36px;
		height: 36px;
		font-size: 15px;
		font-weight: 600;
		color: var(--live);
		background: color-mix(in srgb, var(--live) 12%, transparent);
		border-radius: 99px;
	}

	.lines {
		display: flex;
		flex-direction: column;
		gap: 2px;
		min-width: 0;
	}

	.name {
		font-size: 13px;
		font-weight: 500;
		color: var(--ink);
	}

	.email {
		font-size: 12.5px;
		color: var(--ink-dim);
		overflow: hidden;
		text-overflow: ellipsis;
		white-space: nowrap;
	}

	.version {
		font-family: var(--mono);
		font-size: 11.5px;
		color: var(--ink-faint);
	}

	/* The plan name is the one thing in the dialog set at display size: it is
	   the answer to the question that opens this dialog most often. */
	.plan-head {
		display: flex;
		align-items: baseline;
		gap: 10px;
	}

	.plan-name {
		font-size: 24px;
		font-weight: 600;
		letter-spacing: -0.02em;
		color: var(--ink-bright);
	}

	.tag {
		padding: 0 7px;
		font-size: 10.5px;
		font-weight: 500;
		line-height: 17px;
		color: var(--ink-dim);
		background: var(--raised);
		border-radius: 99px;
	}

	.tag.caution {
		color: var(--caution);
		background: color-mix(in srgb, var(--caution) 14%, transparent);
	}

	.plan-line,
	.muted {
		margin: 6px 0 0;
		font-size: 12.5px;
		line-height: 1.55;
		color: var(--ink-dim);
	}

	.muted {
		margin: 8px 0 0;
		font-size: 12px;
		color: var(--ink-faint);
	}

	.spin-row {
		display: inline-flex;
		align-items: center;
		gap: 6px;
		margin: 0;
	}

	.spin {
		display: inline-flex;
		animation: spin 0.9s linear infinite;
	}

	@keyframes spin {
		to {
			transform: rotate(360deg);
		}
	}

	@media (prefers-reduced-motion: reduce) {
		.spin {
			animation: none;
		}
	}

	.meter {
		height: 3px;
		margin-top: 12px;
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

	.meter span.low {
		background: var(--caution);
	}

	.problem {
		margin: 10px 0 0;
		font-size: 12px;
		line-height: 1.5;
		color: var(--alert);
	}

	.actions {
		display: flex;
		justify-content: flex-end;
		gap: 8px;
		margin-top: 14px;
	}

	.confirm .actions {
		margin-top: 0;
	}

	/* Cancel is deliberately the quietest control on the page: available, not
	   invited. It only turns red once the user has asked for it. */
	.btn.quiet {
		color: var(--ink-faint);
		border-color: transparent;
	}

	.btn.quiet:hover:not(:disabled) {
		color: var(--alert);
		background: color-mix(in srgb, var(--alert) 10%, transparent);
	}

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
