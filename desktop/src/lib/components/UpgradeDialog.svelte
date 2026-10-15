<script lang="ts">
	import Icon from './Icon.svelte';
	import { Cancel01Icon, Tick02Icon, Loading03Icon } from '@hugeicons/core-free-icons';
	import type { Plan, RpcError, Checkout } from '$lib/rpc';

	let {
		open,
		plans,
		loading,
		currentTier,
		busy,
		checkout,
		problem,
		onchoose,
		onrefresh,
		onclose
	}: {
		open: boolean;
		plans: Plan[];
		loading: boolean;
		currentTier: string;
		/** The plan id a checkout is being started for, or null. */
		busy: string | null;
		/** Set once the browser has been opened; the dialog then waits for payment. */
		checkout: Checkout | null;
		problem: RpcError | null;
		onchoose: (planId: string) => void;
		onrefresh: () => void;
		onclose: () => void;
	} = $props();

	type Interval = 'monthly' | 'yearly';
	let interval = $state<Interval>('yearly');

	const order = ['free', 'pro', 'team', 'enterprise'];

	// The cloud stores "monthly" / "yearly"; the mock once said "month". Match
	// loosely so a wording change on either side cannot hide a plan.
	function intervalOf(p: Plan): Interval | null {
		if (!p.billingInterval) return null;
		return /year/i.test(p.billingInterval) ? 'yearly' : 'monthly';
	}

	// One column per tier. A tier with two plans (monthly + yearly) shows the
	// one matching the toggle; a tier with one plan (free, enterprise) always
	// shows that one, whatever the toggle says.
	let columns = $derived.by(() => {
		const tiers = [...new Set(plans.map((p) => p.tier))].sort(
			(a, b) => order.indexOf(a) - order.indexOf(b)
		);
		return tiers.map((tier) => {
			const of = plans.filter((p) => p.tier === tier);
			const plan = of.find((p) => intervalOf(p) === interval) ?? of[0];
			const monthly = of.find((p) => intervalOf(p) === 'monthly');
			const yearly = of.find((p) => intervalOf(p) === 'yearly');
			return { tier, plan, monthly, yearly };
		});
	});

	let hasIntervals = $derived(columns.some((c) => c.monthly && c.yearly));

	function usd(p: Plan | undefined): number | null {
		const v = p?.prices?.USD ?? (p?.prices ? Object.values(p.prices)[0] : undefined);
		return v == null ? null : Number(v);
	}

	function currency(p: Plan): string {
		if (!p.prices) return 'USD';
		return 'USD' in p.prices ? 'USD' : Object.keys(p.prices)[0];
	}

	function symbol(c: string): string {
		return c === 'USD' ? '$' : c === 'NGN' ? '₦' : c + ' ';
	}

	function money(n: number): string {
		return Number.isInteger(n) ? String(n) : n.toFixed(2);
	}

	// The yearly saving, from the first tier that has both prices. Shown on
	// the toggle so the choice carries its own reason.
	let saving = $derived.by(() => {
		for (const c of columns) {
			const m = usd(c.monthly);
			const y = usd(c.yearly);
			if (m && y) return Math.round((1 - y / (m * 12)) * 100);
		}
		return 0;
	});

	function rank(tier: string): number {
		return order.indexOf(tier);
	}

	function label(t: string): string {
		return t.charAt(0).toUpperCase() + t.slice(1);
	}

	function facts(plan: Plan): string[] {
		const out: string[] = [];
		out.push(
			plan.promptLimitMonthly < 0 ? 'Unlimited AI prompts' : `${plan.promptLimitMonthly} AI prompts a month`
		);
		if (plan.tier === 'free') out.push('Ask, Explain and Describe');
		if (plan.tier === 'pro' || plan.tier === 'team') {
			out.push('Ask with sample rows from the open table');
			out.push('Every AI tool, including new ones as they ship');
			out.push('Cancel any time from the app');
		}
		if (plan.tier === 'enterprise') out.push('SSO and a signed agreement');
		return out;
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
	<div class="dialog" role="dialog" aria-modal="true" aria-label="Choose a plan" tabindex="-1">
		<button class="dismiss" onclick={onclose} disabled={!!busy} aria-label="Close">
			<Icon icon={Cancel01Icon} size="16" />
		</button>

		{#if checkout}
			<div class="waiting">
				<span class="spin"><Icon icon={Loading03Icon} size="22" /></span>
				<h2>Finish paying in your browser</h2>
				<p class="lede">
					The checkout page opened in your browser. This window updates on its own once payment
					goes through — usually within a few seconds.
				</p>
				<div class="row">
					<a class="btn" href={checkout.url} target="_blank" rel="noreferrer">Open checkout again</a>
					<button class="btn primary" onclick={onrefresh}>I've paid — check now</button>
				</div>
			</div>
		{:else}
			<div class="head">
				<div>
					<h2>Plans</h2>
					<p class="lede">Prompts count per calendar month and reset on the 1st (UTC). Your databases stay on this machine on every plan.</p>
				</div>

				{#if hasIntervals}
					<div class="interval" role="radiogroup" aria-label="Billing interval">
						<button
							role="radio"
							aria-checked={interval === 'monthly'}
							onclick={() => (interval = 'monthly')}
						>
							Monthly
						</button>
						<button
							role="radio"
							aria-checked={interval === 'yearly'}
							onclick={() => (interval = 'yearly')}
						>
							Yearly
							{#if saving > 0}<span class="save">−{saving}%</span>{/if}
						</button>
					</div>
				{/if}
			</div>

			{#if loading}
				<p class="note">Loading plans…</p>
			{:else}
				<div class="plans" style:--cols={columns.length}>
					{#each columns as { tier, plan, monthly, yearly } (tier)}
						{@const current = tier === currentTier}
						{@const below = rank(tier) < rank(currentTier)}
						{@const price = usd(plan)}
						{@const cur = currency(plan)}
						{@const perMonth = price != null && intervalOf(plan) === 'yearly' ? price / 12 : price}
						<section class="plan" class:lit={tier === 'pro'} class:current>
							<div class="plan-head">
								<span class="name">{plan.name.replace(/\s*\(.*\)\s*$/, '') || label(tier)}</span>
								{#if current}<span class="tag">Your plan</span>{/if}
							</div>

							<div class="price">
								{#if price != null && perMonth != null}
									<span class="amount">{symbol(cur)}{money(perMonth)}</span>
									<span class="per">/ month</span>
								{:else if tier === 'enterprise'}
									<span class="amount">Custom</span>
								{:else}
									<span class="amount">{symbol(cur)}0</span>
								{/if}
							</div>
							<p class="billing">
								{#if price != null && intervalOf(plan) === 'yearly'}
									Billed {symbol(cur)}{money(price)} a year
								{:else if price != null}
									Billed monthly{yearly && usd(yearly) != null ? ` · ${symbol(cur)}${money(usd(yearly)!)} a year if paid yearly` : ''}
								{:else if tier === 'enterprise'}
									Priced per agreement
								{:else}
									No card, no account needed to query
								{/if}
							</p>

							<ul class="facts">
								{#each facts(plan) as f (f)}
									<li><Icon icon={Tick02Icon} size="13" />{f}</li>
								{/each}
							</ul>

							{#if current}
								<button class="btn" disabled>Current plan</button>
							{:else if tier === 'enterprise'}
								<a class="btn" href="mailto:hello@queryflow.studio?subject=Enterprise%20plan">Talk to us</a>
							{:else if below || price == null}
								<button class="btn" disabled>Included</button>
							{:else}
								<button
									class="btn primary"
									onclick={() => onchoose(plan.id)}
									disabled={!!busy}
								>
									{busy === plan.id ? 'Opening your browser…' : `Get ${plan.name.replace(/\s*\(.*\)\s*$/, '')}`}
								</button>
							{/if}
						</section>
					{/each}
				</div>
			{/if}

			{#if problem}
				<p class="problem">{problem.message}</p>
			{/if}
		{/if}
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
		width: min(720px, calc(100vw - 48px));
		max-height: calc(100vh - 48px);
		overflow: auto;
		padding: 26px 26px 24px;
		background: var(--panel);
		border: 1px solid var(--rule);
		border-radius: var(--radius-lg);
		box-shadow: var(--shadow-modal);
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

	.head {
		display: flex;
		align-items: flex-start;
		justify-content: space-between;
		gap: 24px;
		margin-bottom: 20px;
		padding-right: 28px;
	}

	h2 {
		margin: 0;
		font-size: 18px;
		font-weight: 600;
		letter-spacing: -0.01em;
		color: var(--ink-bright);
	}

	.lede,
	.note {
		margin: 6px 0 0;
		max-width: 50ch;
		font-size: 12.5px;
		line-height: 1.55;
		color: var(--ink-dim);
	}

	/* Segmented pill: one border around both, the chosen half raised. The
	   saving lives on the Yearly half so the choice carries its own reason. */
	.interval {
		display: flex;
		flex: none;
		padding: 3px;
		margin-top: 2px;
		background: var(--base);
		border: 1px solid var(--rule);
		border-radius: 99px;
	}

	.interval button {
		display: flex;
		align-items: center;
		gap: 6px;
		height: 26px;
		padding: 0 12px;
		font-size: 12px;
		font-weight: 500;
		color: var(--ink-dim);
		border-radius: 99px;
		transition: color var(--tick), background var(--tick);
	}

	.interval button[aria-checked='true'] {
		color: var(--ink-bright);
		background: var(--raised);
	}

	.save {
		font-size: 10.5px;
		font-weight: 600;
		color: var(--live);
	}

	.plans {
		display: grid;
		grid-template-columns: repeat(var(--cols, 3), minmax(0, 1fr));
		gap: 10px;
	}

	.plan {
		display: flex;
		flex-direction: column;
		gap: 6px;
		padding: 18px 18px 16px;
		background: var(--surface);
		border: 1px solid var(--rule);
		border-radius: var(--radius);
	}

	/* The one plan we want chosen carries the only coloured edge in the
	   dialog; the current plan is marked by a tag, not restyled, so "you are
	   here" and "go here" never compete for the same signal. */
	.plan.lit {
		border-color: color-mix(in srgb, var(--live) 45%, transparent);
		background: color-mix(in srgb, var(--live) 4%, var(--surface));
	}

	.plan-head {
		display: flex;
		align-items: center;
		justify-content: space-between;
		gap: 8px;
		min-height: 20px;
	}

	.name {
		font-size: 13px;
		font-weight: 600;
		color: var(--ink-bright);
	}

	.tag {
		padding: 1px 7px;
		font-size: 10.5px;
		font-weight: 500;
		white-space: nowrap;
		color: var(--ink-dim);
		background: var(--raised);
		border-radius: 99px;
	}

	.price {
		display: flex;
		align-items: baseline;
		gap: 4px;
		margin-top: 6px;
	}

	.amount {
		font-size: 28px;
		font-weight: 600;
		letter-spacing: -0.03em;
		line-height: 1;
		color: var(--ink-bright);
		font-variant-numeric: tabular-nums;
	}

	.per {
		font-size: 12px;
		color: var(--ink-faint);
	}

	.billing {
		min-height: 2.6em;
		margin: 0;
		font-size: 11.5px;
		line-height: 1.5;
		color: var(--ink-faint);
	}

	.facts {
		display: flex;
		flex-direction: column;
		gap: 7px;
		flex: 1;
		margin: 4px 0 14px;
		padding: 12px 0 0;
		list-style: none;
		border-top: 1px solid var(--rule-soft);
	}

	.facts li {
		display: flex;
		align-items: flex-start;
		gap: 8px;
		font-size: 12px;
		line-height: 1.45;
		color: var(--ink);
	}

	.facts :global(svg) {
		flex: none;
		margin-top: 2px;
		color: var(--live);
	}

	.plan .btn {
		width: 100%;
		text-decoration: none;
	}

	.waiting {
		display: flex;
		flex-direction: column;
		align-items: center;
		text-align: center;
		padding: 18px 0 6px;
	}

	.waiting .lede {
		margin-bottom: 20px;
	}

	.spin {
		display: flex;
		margin-bottom: 14px;
		color: var(--live);
		animation: turn 1.1s linear infinite;
	}

	@keyframes turn {
		to {
			transform: rotate(360deg);
		}
	}

	@media (prefers-reduced-motion: reduce) {
		.spin {
			animation: none;
		}
	}

	.row {
		display: flex;
		gap: 8px;
	}

	.row .btn {
		text-decoration: none;
	}

	.problem {
		margin: 16px 0 0;
		padding: 9px 12px;
		font-size: 12px;
		line-height: 1.5;
		color: var(--alert);
		background: color-mix(in srgb, var(--alert) 9%, transparent);
		border: 1px solid color-mix(in srgb, var(--alert) 30%, transparent);
		border-radius: var(--radius-sm);
	}

	@media (max-width: 640px) {
		.plans {
			grid-template-columns: 1fr;
		}

		.head {
			flex-direction: column;
			gap: 12px;
		}
	}
</style>
