<script lang="ts">
	import Icon from './Icon.svelte';
	import XIcon from 'phosphor-svelte/lib/XIcon';
	import CircleNotchIcon from 'phosphor-svelte/lib/CircleNotchIcon';
	import { AI_PROVIDERS, asRpcError, rpc, usingFixtures, type AiProvider, type AiSettings, type RpcError } from '$lib/rpc';
	import { updater, checkForUpdate, installAndRestart, loadVersion } from '$lib/updater.svelte';

	let {
		open,
		settings,
		onsaved,
		onclose
	}: {
		open: boolean;
		settings: AiSettings | null;
		onsaved: (s: AiSettings) => void;
		onclose: () => void;
	} = $props();

	let provider = $state<AiProvider>('openai');
	let model = $state('');
	let key = $state('');
	let busy = $state<'save' | 'clear' | null>(null);
	let problem = $state<RpcError | null>(null);

	let configured = $derived(settings?.configured === true);
	let meta = $derived(AI_PROVIDERS.find((p) => p.id === provider) ?? AI_PROVIDERS[0]);
	// Switching provider means the stored key belongs to the other one, so a
	// new key is required rather than silently reusing the old.
	let needsKey = $derived(!configured || provider !== settings?.provider);

	// Reset the form from what core reports each time the dialog opens, so an
	// abandoned edit never lingers into the next visit. The key field always
	// starts empty: core never hands the key back.
	$effect(() => {
		if (!open) return;
		loadVersion();
		provider = (settings?.provider || 'openai') as AiProvider;
		model = settings?.model ?? '';
		key = '';
		problem = null;
	});

	async function save(e: SubmitEvent) {
		e.preventDefault();
		busy = 'save';
		problem = null;
		try {
			const saved = await rpc<AiSettings>('ai_settings_set', {
				provider,
				model,
				key: key.trim() || undefined
			});
			key = '';
			onsaved(saved);
		} catch (err) {
			problem = asRpcError(err);
		} finally {
			busy = null;
		}
	}

	async function clear() {
		busy = 'clear';
		problem = null;
		try {
			await rpc('ai_settings_clear');
			onsaved({ configured: false, provider: '', model: '' });
		} catch (err) {
			problem = asRpcError(err);
		} finally {
			busy = null;
		}
	}

	async function openKeyPage() {
		if (usingFixtures) {
			window.open(meta.keyUrl, '_blank');
			return;
		}
		const { openUrl } = await import('@tauri-apps/plugin-opener');
		await openUrl(meta.keyUrl);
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
	<div class="dialog" role="dialog" aria-modal="true" aria-label="Settings" tabindex="-1">
		<button class="dismiss" onclick={onclose} disabled={!!busy} aria-label="Close">
			<Icon icon={XIcon} size="16" />
		</button>

		<h2>Settings</h2>

		<section>
			<h3>AI provider</h3>
			<p class="lead">
				Ask, Explain and Describe use your own API key. Requests go straight from this machine to the
				provider you choose; the key is stored in your system keychain.
			</p>

			<form onsubmit={save}>
				<label class="field">
					<span>Provider</span>
					<!-- Model ids differ per provider (gpt-4.1-mini vs openai/gpt-4.1-mini), so a switch falls back to the new default. -->
					<select class="input" bind:value={provider} onchange={() => (model = '')} disabled={!!busy}>
						{#each AI_PROVIDERS as p (p.id)}
							<option value={p.id}>{p.name}</option>
						{/each}
					</select>
				</label>

				<label class="field">
					<span>API key</span>
					<input
						class="input mono"
						type="password"
						bind:value={key}
						autocomplete="off"
						spellcheck="false"
						disabled={!!busy}
						required={needsKey}
						placeholder={needsKey ? 'Paste your key' : 'Stored in your keychain — leave blank to keep'}
					/>
					<button type="button" class="link" onclick={openKeyPage}>Get your {meta.name} key</button>
				</label>

				<label class="field">
					<span>Model</span>
					<input
						class="input mono"
						bind:value={model}
						spellcheck="false"
						disabled={!!busy}
						placeholder={meta.defaultModel}
					/>
				</label>

				{#if problem}
					<p class="problem">{problem.message}</p>
				{/if}

				<div class="actions">
					{#if configured}
						<button type="button" class="btn quiet" onclick={clear} disabled={!!busy}>
							{busy === 'clear' ? 'Removing…' : 'Remove key'}
						</button>
					{/if}
					<button type="submit" class="btn primary" disabled={!!busy || (needsKey && !key.trim())}>
						{busy === 'save' ? 'Checking key…' : 'Save'}
					</button>
				</div>
			</form>
		</section>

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
						<span class="spin"><Icon icon={CircleNotchIcon} size="14" /></span>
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
{/if}

<style>
	.scrim {
		position: fixed;
		inset: 0;
		z-index: 50;
		cursor: default;
		background: rgb(9 9 11 / 62%);
		transition: opacity 200ms var(--ease-out);
	}

	/* Entrance only; closing is instant because the user is done with it.
	   `scale` is its own property here so it composes with the centring
	   transform instead of replacing it. */
	@starting-style {
		.scrim {
			opacity: 0;
		}

		.dialog {
			opacity: 0;
			scale: 0.97;
		}
	}

	.dialog {
		position: fixed;
		top: 50%;
		left: 50%;
		z-index: 51;
		width: min(440px, calc(100vw - 48px));
		max-height: calc(100vh - 48px);
		overflow: auto;
		padding: 24px 26px 8px;
		transform: translate(-50%, -50%);
		background: var(--panel);
		border: 1px solid var(--rule);
		border-radius: var(--radius-lg);
		box-shadow: var(--shadow-modal);
		transition: opacity 200ms var(--ease-out), scale 200ms var(--ease-out);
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

	h3 {
		margin: 0;
		font-size: 13px;
		font-weight: 600;
		color: var(--ink);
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

	form {
		display: flex;
		flex-direction: column;
		gap: 12px;
		margin-top: 14px;
	}

	.field {
		display: flex;
		flex-direction: column;
		gap: 5px;
		font-size: 12px;
		color: var(--ink-dim);
	}

	.field .input {
		width: 100%;
	}

	.mono {
		font-family: var(--mono);
	}

	.link {
		align-self: flex-start;
		padding: 0;
		font-size: 11.5px;
		color: var(--live);
	}

	.link:hover {
		text-decoration: underline;
	}

	.about {
		display: flex;
		align-items: center;
		justify-content: space-between;
		gap: 12px;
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

	.version {
		font-family: var(--mono);
		font-size: 11.5px;
		color: var(--ink-faint);
	}

	.lead,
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

	.problem {
		margin: 0;
		font-size: 12px;
		line-height: 1.5;
		color: var(--alert);
	}

	.actions {
		display: flex;
		justify-content: flex-end;
		gap: 8px;
		margin-top: 2px;
	}

	/* Remove is the quietest control: available, not invited. */
	.btn.quiet {
		color: var(--ink-faint);
		border-color: transparent;
	}

	.btn.quiet:hover:not(:disabled) {
		color: var(--alert);
		background: color-mix(in srgb, var(--alert) 10%, transparent);
	}
</style>
