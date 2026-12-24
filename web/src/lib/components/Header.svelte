<script lang="ts">
	import { page } from '$app/state';
	import { onMount } from 'svelte';
	import { dueRenders } from '#lib/format.ts';
	import type { Health } from '#lib/types.ts';
	import Activity from './Activity.svelte';
	import ResponsiveNav from './ResponsiveNav.svelte';
	import Logo from './Logo.svelte';
	import { refreshUnseen, unseen } from '#lib/unseen.svelte.ts';

	const links = [
		{ href: '/', label: 'Search', match: (p: string) => p === '/' || p.startsWith('/assets') },
		{ href: '/changes', label: 'Changes' },
		{ href: '/programs', label: 'Programs' },
		{ href: '/wildcards', label: 'Wildcards' },
		{ href: '/runs', label: 'Runs' },
		{ href: '/settings', label: 'Settings' }
	];

	const fresh = $derived(unseen.count > 0 ? unseen.count + (unseen.capped ? '+' : '') : '');

	let health = $state<Health | null>(null);
	let open = $state(false);
	let anchor = $state<HTMLElement>();

	async function load() {
		try {
			health = await (await fetch('/api/health')).json();
		} catch {
			health = { status: 'unreachable' };
		}
	}

	onMount(() => {
		load();
		refreshUnseen();
		const t = setInterval(() => {
			load();
			refreshUnseen();
		}, 30_000);
		return () => clearInterval(t);
	});

	const current = (l: (typeof links)[number]) =>
		l.match ? l.match(page.url.pathname) : page.url.pathname.startsWith(l.href);

	const queued = $derived(health?.render_queue ? dueRenders(health.render_queue) : null);
	const summary = $derived.by(() => {
		if (!health) return '';
		if (health.status === 'unreachable') return 'Recon unreachable';
		// Without its database, Recon knows nothing of the rest.
		if (health.database === 'unreachable') return 'Database unreachable';
		const down = [];
		if (health.sync === 'failing') down.push('sync failing');
		if (health.render === 'unreachable') down.push('Chrome unreachable');
		return down.length ? down.join(' · ') : 'All services up';
	});
</script>

<svelte:window
	onpointerdown={(e) => open && anchor && !anchor.contains(e.target as Node) && (open = false)}
/>

<header>
	<div class="bar">
		<a class="brand" href="/"><Logo /> Recon</a>
		<ResponsiveNav id="main-links" label="Main" badge={fresh} badgeLabel="{fresh} unseen changes">
			{#each links as l (l.href)}
				<a class="nav" href={l.href} aria-current={current(l) ? 'page' : undefined}>
					{l.label}
					{#if l.href === '/changes' && fresh}
						<span class="count num" aria-label="{unseen.count}{unseen.capped ? ' or more' : ''} unseen">{fresh}</span>
					{/if}
				</a>
			{/each}
		</ResponsiveNav>
		{#if health}
			<div class="status" bind:this={anchor}>
				<button
					class="health"
					class:degraded={health.status !== 'ok'}
					aria-expanded={open}
					aria-haspopup="dialog"
					onclick={() => (open = !open)}
				>
					<span class="dot" aria-hidden="true"></span>
					<span>{summary}{#if queued !== null}<span class="num queue">render queue {queued}</span>{/if}</span>
				</button>
				{#if open}<Activity onclose={() => (open = false)} />{/if}
			</div>
		{/if}
	</div>
</header>

<style>
	header {
		position: relative;
		z-index: 40;
		flex: none;
		border-bottom: 1px solid var(--line);
		background: var(--bg);
	}
	.bar {
		max-width: 1920px;
		margin: 0 auto;
		padding: 0 24px;
		min-height: 56px;
		display: flex;
		align-items: center;
		gap: 24px;
		flex-wrap: wrap;
	}
	.brand {
		display: inline-flex;
		align-items: center;
		gap: 10px;
		text-decoration: none;
		color: var(--text-strong);
		font-weight: 650;
		font-size: 17px;
		letter-spacing: -.035em;
	}
	.nav {
		font-size: 13px;
		font-weight: 500;
		color: var(--muted);
		text-decoration: none;
		height: 32px;
		padding: 0 10px;
		border-radius: 6px;
		display: inline-flex;
		align-items: center;
		gap: 6px;
	}
	.count {
		font-size: 11px;
		font-weight: 600;
		padding: 1px 6px;
		border-radius: 999px;
		background: var(--info-bg);
		color: var(--info-text);
	}
	.nav[aria-current='page'] {
		color: var(--accent-text);
		background: var(--accent-soft);
	}
	.status {
		position: relative;
		margin-left: auto;
	}
	.health {
		display: inline-flex;
		background: none;
		border: 0;
		min-height: 44px;
		padding: 4px 0;
		cursor: pointer;
		font: inherit;
		align-items: center;
		gap: 8px;
		font-size: 12px;
		color: var(--muted);
		text-decoration: none;
	}
	.health .dot {
		width: 8px;
		height: 8px;
		color: var(--accent);
	}
	.health.degraded .dot {
		color: var(--bad);
	}
	.queue::before { content: ' · '; }
	@media (max-width: 980px) {
		.bar {
			padding: 0 16px;
			gap: 4px;
			flex-wrap: nowrap;
		}
		.health {
			text-align: right;
			text-wrap: balance;
		}
		.nav {
			padding: 0 14px;
			font-size: 14px;
		}
	}
	@media (max-width: 480px) {
		.queue {
			display: block;
			font-size: 11px;
			color: var(--faint);
		}
		.queue::before { content: none; }
	}
	@media (hover: hover) {
		.nav:hover,
		.health:hover {
			color: var(--text-strong);
		}
	}
</style>
