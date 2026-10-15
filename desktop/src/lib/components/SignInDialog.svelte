<script lang="ts">
	import Icon from './Icon.svelte';
	import Mark from './Mark.svelte';
	import {
		Cancel01Icon,
		Mail01Icon,
		ArrowLeft01Icon,
		SparklesIcon,
		ShieldKeyIcon
	} from '@hugeicons/core-free-icons';
	import type { RpcError } from '$lib/rpc';

	let {
		open,
		busy,
		onsignin,
		onrequestcode,
		onverifycode,
		onclose
	}: {
		open: boolean;
		busy: string | null;
		onsignin: (provider: 'google') => void;
		onrequestcode: (email: string) => Promise<void>;
		onverifycode: (email: string, code: string) => Promise<void>;
		onclose: () => void;
	} = $props();

	let mode = $state<'choose' | 'email' | 'code'>('choose');
	let email = $state('');
	let code = $state('');
	let problem = $state<RpcError | null>(null);

	// Reopening after a failure should not show the previous attempt's error.
	$effect(() => {
		if (open) {
			mode = 'choose';
			code = '';
			problem = null;
		}
	});

	async function sendCode() {
		problem = null;
		try {
			await onrequestcode(email);
			mode = 'code';
		} catch (err) {
			problem = err as RpcError;
		}
	}

	async function submitCode() {
		problem = null;
		try {
			await onverifycode(email, code);
			onclose();
		} catch (err) {
			problem = err as RpcError;
		}
	}
</script>

<svelte:window
	onkeydown={(e) => {
		if (e.key === 'Escape' && open && !busy) onclose();
	}}
/>

{#if open}
	<button class="scrim" aria-label="Close" onclick={() => !busy && onclose()}></button>

	<!-- svelte-ignore a11y_no_noninteractive_element_interactions -->
	<div class="dialog" role="dialog" aria-modal="true" aria-label="Sign in to QueryFlow" tabindex="-1">
		<button class="dismiss" onclick={onclose} disabled={!!busy} aria-label="Close">
			<Icon icon={Cancel01Icon} size="16" />
		</button>

		<div class="crest">
			<Mark size={19} />
		</div>

		<h2>Sign in to QueryFlow Studio</h2>
		<p class="lede">
			An account unlocks the AI features. Your databases and connection strings stay on this
			machine either way.
		</p>

		{#if mode === 'choose'}
			<div class="providers">
				<button class="provider" onclick={() => onsignin('google')} disabled={!!busy}>
					<!-- Google's brand mark in its official colours; a monochrome icon
					     reads as a generic "G", not as the provider. -->
					<svg width="17" height="17" viewBox="0 0 48 48" aria-hidden="true">
						<path fill="#EA4335" d="M24 9.5c3.54 0 6.71 1.22 9.21 3.6l6.85-6.85C35.9 2.38 30.47 0 24 0 14.62 0 6.51 5.38 2.56 13.22l7.98 6.19C12.43 13.72 17.74 9.5 24 9.5z"/>
						<path fill="#4285F4" d="M46.98 24.55c0-1.57-.15-3.09-.38-4.55H24v9.02h12.94c-.58 2.96-2.26 5.48-4.78 7.18l7.73 6c4.51-4.18 7.09-10.36 7.09-17.65z"/>
						<path fill="#FBBC05" d="M10.53 28.59c-.48-1.45-.76-2.99-.76-4.59s.27-3.14.76-4.59l-7.98-6.19C.92 16.46 0 20.12 0 24c0 3.88.92 7.54 2.56 10.78l7.97-6.19z"/>
						<path fill="#34A853" d="M24 48c6.48 0 11.93-2.13 15.89-5.81l-7.73-6c-2.15 1.45-4.92 2.3-8.16 2.3-6.26 0-11.57-4.22-13.47-9.91l-7.98 6.19C6.51 42.62 14.62 48 24 48z"/>
					</svg>
					<span>{busy === 'google' ? 'Waiting for your browser…' : 'Continue with Google'}</span>
				</button>
			</div>

			<div class="or"><span>or</span></div>

			<button class="provider quiet" onclick={() => (mode = 'email')} disabled={!!busy}>
				<Icon icon={Mail01Icon} size="17" />
				<span>Email me a code</span>
			</button>
		{:else if mode === 'email'}
			<label class="field">
				<span>Email address</span>
				<input
					class="input"
					bind:value={email}
					type="email"
					spellcheck="false"
					autocomplete="email"
					placeholder="you@example.com"
					onkeydown={(e) => e.key === 'Enter' && sendCode()}
				/>
			</label>

			<div class="row">
				<button class="btn back" onclick={() => (mode = 'choose')}>
					<Icon icon={ArrowLeft01Icon} size="15" />
					Back
				</button>
				<button class="btn primary" onclick={sendCode} disabled={!email.trim() || !!busy}>
					{busy === 'code' ? 'Sending' : 'Send code'}
				</button>
			</div>
		{:else}
			<p class="sent">
				A 6-digit code is on its way to <strong>{email}</strong>. It expires in 10 minutes.
			</p>

			<label class="field">
				<span>Code</span>
				<input
					class="input code"
					bind:value={code}
					inputmode="numeric"
					maxlength="6"
					spellcheck="false"
					placeholder="000000"
					onkeydown={(e) => e.key === 'Enter' && submitCode()}
				/>
			</label>

			<div class="row">
				<button class="btn back" onclick={() => (mode = 'email')}>
					<Icon icon={ArrowLeft01Icon} size="15" />
					Back
				</button>
				<button class="btn primary" onclick={submitCode} disabled={code.length < 6 || !!busy}>
					{busy === 'verify' ? 'Checking' : 'Sign in'}
				</button>
			</div>
		{/if}

		{#if problem}
			<p class="problem">{problem.message}</p>
		{/if}

		<div class="assurances">
			<span><Icon icon={ShieldKeyIcon} size="13" /> Connection strings never leave this machine</span>
			<span><Icon icon={SparklesIcon} size="13" /> 10 free AI prompts a day</span>
		</div>
	</div>
{/if}

<style>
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
		display: flex;
		flex-direction: column;
		width: min(400px, calc(100vw - 48px));
		padding: 26px 28px 0;
		background: var(--panel);
		border: 1px solid var(--rule);
		border-radius: var(--radius-lg);
		box-shadow: var(--shadow-modal);
		overflow: hidden;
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

	.crest {
		display: flex;
		align-items: center;
		justify-content: center;
		width: 34px;
		height: 34px;
		margin-bottom: 16px;
		background: color-mix(in srgb, var(--live) 12%, transparent);
		border-radius: var(--radius);
	}

	h2 {
		margin: 0;
		font-size: 17px;
		font-weight: 600;
		letter-spacing: -0.01em;
		color: var(--ink-bright);
	}

	.lede {
		margin: 7px 0 20px;
		font-size: 12px;
		line-height: 1.6;
		color: var(--ink-faint);
	}

	.providers {
		display: flex;
		flex-direction: column;
		gap: 8px;
	}

	.provider {
		display: flex;
		align-items: center;
		gap: 11px;
		width: 100%;
		height: 40px;
		padding: 0 13px;
		font-size: 13px;
		font-weight: 500;
		text-align: left;
    justify-content: center;
		color: var(--ink);
		background: var(--surface);
		border: 1px solid var(--rule);
		border-radius: var(--radius-sm);
		transition: color var(--tick), background var(--tick), border-color var(--tick);
	}

	.provider:hover:not(:disabled) {
		color: var(--ink-bright);
		background: var(--raised);
		border-color: var(--rule-strong);
	}

	.provider:disabled {
		color: var(--ink-faint);
		cursor: default;
	}

	.provider.quiet {
		background: transparent;
		color: var(--ink-dim);
	}

	.or {
		display: flex;
		align-items: center;
		gap: 12px;
		margin: 16px 0;
		font-size: 11px;
		color: var(--ink-faint);
	}

	.or::before,
	.or::after {
		content: '';
		flex: 1;
		height: 1px;
		background: var(--rule);
	}

	.field {
		display: flex;
		flex-direction: column;
		gap: 6px;
	}

	.field span {
		font-size: 12px;
		font-weight: 500;
		color: var(--ink-dim);
	}

	.field input {
		width: 100%;
		height: 38px;
		padding: 0 11px;
		font-family: var(--mono);
		font-size: 13px;
	}

	.code {
		font-size: 20px !important;
		letter-spacing: 0.34em;
		text-align: center;
	}

	.sent {
		margin: 0 0 16px;
		font-size: 12px;
		line-height: 1.6;
		color: var(--ink-dim);
	}

	.sent strong {
		font-family: var(--mono);
		font-weight: 500;
		color: var(--ink-bright);
	}

	.row {
		display: flex;
		gap: 8px;
		margin-top: 14px;
	}

	.row .btn {
		height: 36px;
	}

	.primary {
		flex: 1;
	}

	.problem {
		margin: 14px 0 0;
		padding: 8px 10px;
		font-size: 12px;
		line-height: 1.5;
		color: var(--alert);
		background: color-mix(in srgb, var(--alert) 9%, transparent);
		border: 1px solid color-mix(in srgb, var(--alert) 30%, transparent);
		border-radius: var(--radius-sm);
	}

	.assurances {
		display: flex;
		flex-direction: column;
		gap: 7px;
		margin: 22px -28px 0;
		padding: 13px 28px;
		border-top: 1px solid var(--rule);
		background: var(--surface);
	}

	.assurances span {
		display: flex;
		align-items: center;
		gap: 8px;
		font-size: 11px;
		color: var(--ink-faint);
	}
</style>
