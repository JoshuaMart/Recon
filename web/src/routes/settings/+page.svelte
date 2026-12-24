<script lang="ts">
	import { goto } from '$app/navigation';
	import { page } from '$app/state';
	import { onMount } from 'svelte';
	import { api, message } from '#lib/api.ts';
	import type { Health, Settings } from '#lib/types.ts';
	import ResponsiveNav from '#lib/components/ResponsiveNav.svelte';
	import Configuration from './Configuration.svelte';
	import HealthTiles from './HealthTiles.svelte';
	import Notifications from './Notifications.svelte';
	import SavedSearches from './SavedSearches.svelte';

	let settings = $state<Settings | null>(null);
	let health = $state<Health | null>(null);
	let loadError = $state('');
	let loggingOut = $state(false);
	let logoutError = $state('');

	const sections = [
		{ id: 'overview', label: 'Overview', icon: 'M3 3h7v7H3zM14 3h7v7h-7zM3 14h7v7H3zM14 14h7v7h-7z' },
		{ id: 'saved', label: 'Saved searches', icon: 'M5 21V5a2 2 0 0 1 2-2h10a2 2 0 0 1 2 2v16l-7-5z' },
		{ id: 'notifications', label: 'Notifications', icon: 'M5 10a7 7 0 0 1 14 0q0 5 2 7H3q2-2 2-7M10 21h4' },
		{ id: 'config', label: 'Configuration', icon: 'M3 7h3m5 0h10M3 17h10m5 0h3M6 7a2.5 2.5 0 1 0 5 0a2.5 2.5 0 1 0-5 0M13 17a2.5 2.5 0 1 0 5 0a2.5 2.5 0 1 0-5 0' }
	];
	const current = $derived(sections.find((s) => s.id === page.url.searchParams.get('section')) ?? sections[0]);

	async function loadHealth() {
		try {
			// Not through api: it is public, and a 503 still has a body.
			health = await (await fetch('/api/health')).json();
		} catch {
			health = { status: 'unreachable' };
		}
	}

	async function loadSettings() {
		loadError = '';
		try {
			settings = await api.get<Settings>('/api/settings');
		} catch (e) {
			loadError = message(e);
		}
	}

	onMount(() => {
		loadSettings();
		loadHealth();
		const t = setInterval(loadHealth, 30_000);
		return () => clearInterval(t);
	});

	async function logout() {
		loggingOut = true;
		logoutError = '';
		try {
			await api.del('/api/session');
			await goto('/login');
		} catch {
			logoutError = 'Could not sign out. Try again.';
		} finally {
			loggingOut = false;
		}
	}
</script>

<svelte:head><title>{current.label} · Settings · Recon</title></svelte:head>

<div class="page">
	<div class="sidebar">
		<h1>Settings</h1>
		<ResponsiveNav id="settings-links" label="Settings" title={current.label}>
			{#each sections as section (section.id)}
				<a href={section.id === 'overview' ? '/settings' : '/settings?section=' + section.id}
					aria-current={section === current ? 'page' : undefined}>
					<svg viewBox="0 0 24 24" aria-hidden="true"><path d={section.icon} /></svg>
					{section.label}
				</a>
			{/each}
			<button class="logout" type="button" disabled={loggingOut} onclick={logout}>
				<svg viewBox="0 0 24 24" aria-hidden="true">
					<path d="M10 4H4v16h6M9 12h12m-5-5 5 5-5 5" />
				</svg>
				{loggingOut ? 'Signing out…' : 'Sign out'}
			</button>
		</ResponsiveNav>
		{#if logoutError}<p class="error small" role="alert">{logoutError}</p>{/if}
	</div>
	<div class="content" class:full={current.id === 'config'}>
		<div class="heading">
			<h2>{current.label}</h2>
			{#if current.id === 'overview' && health?.version}
				<span class="small muted mono">Version {health.version}</span>
			{/if}
		</div>
		{#if loadError && (current.id === 'overview' || current.id === 'config')}
			<div class="error failed" role="alert">
				<span>Could not load the configuration: {loadError}</span>
				<button class="btn btn-sm" type="button" onclick={loadSettings}>Retry</button>
			</div>
		{/if}
		{#if current.id === 'overview'}
			<HealthTiles {health} {settings} />
		{/if}
		<!-- Keep drafts, open groups and the existing refresh timers across section changes. -->
		<div hidden={current.id !== 'saved'}>
			<SavedSearches />
		</div>
		<div hidden={current.id !== 'notifications'}>
			<Notifications />
		</div>
		<div hidden={current.id !== 'config'}>
			<div class="how muted">
				<p>Read only: Recon takes its configuration once, when it starts. To change a setting:</p>
				<ul>
					<li>
						<strong>With Docker</strong>, edit <code class="mono">.env</code>, or add the variable to the
						<code class="mono">recon</code> service if <code class="mono">.env</code> has no name for it. Then run
						<code class="mono">make up</code>, or <code class="mono">make prod-up</code> in production: a restart alone does not read it again.
					</li>
					<li><strong>With a configuration file</strong>, edit it, then restart Recon. A variable wins over the file.</li>
				</ul>
			</div>
			{#if settings}
				<Configuration {settings} />
			{:else if !loadError}
				<p class="muted" role="status">Loading configuration…</p>
			{/if}
		</div>
	</div>
</div>

<style>
	.page {
		max-width: 1600px;
		display: grid;
		grid-template-columns: 220px minmax(0, 1fr);
		gap: clamp(32px, 4vw, 64px);
		align-items: start;
		padding-top: clamp(36px, 6vh, 68px);
	}
	.sidebar {
		position: sticky;
		top: 24px;
	}
	/* A name and its value or its button would be too far apart. The configuration has more to say in a row. */
	.content { max-width: 844px; }
	.content.full { max-width: none; }
	h1, h2 {
		display: flex;
		align-items: center;
		min-height: 36px;
		letter-spacing: -.035em;
		font-weight: 600;
	}
	h1 {
		font-size: 20px;
		padding-left: 12px;
		margin-bottom: 20px;
	}
	a, .logout {
		display: flex;
		align-items: center;
		gap: 12px;
		padding: 0 12px;
		min-height: 44px;
		text-decoration: none;
		color: var(--muted);
		font: inherit;
		font-weight: 500;
		border-radius: 8px;
	}
	.logout {
		border: none;
		background: transparent;
		cursor: pointer;
		margin-top: 20px;
		width: 100%;
	}
	.logout:disabled { cursor: wait; }
	svg {
		flex: none;
		width: 17px;
		height: 17px;
		fill: none;
		stroke: currentColor;
		stroke-width: 1.7;
		stroke-linecap: round;
		stroke-linejoin: round;
	}
	@media (hover: hover) {
		a:hover, .logout:hover {
			background: var(--control);
			color: var(--text-strong);
		}
	}
	a[aria-current] {
		color: var(--accent-text);
		background: var(--accent-soft);
	}
	.heading {
		position: relative;
		min-height: 36px;
		display: flex;
		align-items: center;
		justify-content: space-between;
		flex-wrap: wrap;
		gap: 8px;
		margin-bottom: 20px;
	}
	h2 { font-size: 26px; }
	.failed {
		display: flex;
		align-items: center;
		justify-content: space-between;
		gap: 12px;
		margin-bottom: 20px;
	}
	.how {
		font-size: 14px;
		margin: -6px 0 24px;
	}
	.how p { margin: 0; }
	.how ul {
		margin: 6px 0 0;
		padding-left: 18px;
	}
	.how code { white-space: nowrap; }
	.how strong {
		color: var(--text-body);
		font-weight: 500;
	}
	@media (max-width: 980px) {
		.page {
			padding-top: 18px;
			grid-template-columns: minmax(0, 1fr) auto;
			gap: 0;
			align-items: center;
		}
		.sidebar, .content { display: contents; }
		h1 {
			grid-column: 1 / -1;
			margin: 0;
			padding: 0;
			font-size: 25px;
		}
		.logout { margin-top: 6px; }
		.sidebar .error, .content > :global(:not(.heading)) { grid-column: 1 / -1; }
		.heading {
			grid-column: 2;
			grid-row: 2;
			justify-content: flex-end;
			margin-bottom: 14px;
			height: 44px;
		}
		/* The menu shows it already. */
		.heading h2 {
			position: absolute;
			width: 1px;
			height: 1px;
			min-height: 0;
			overflow: hidden;
			clip: rect(0 0 0 0);
		}
		.heading > .mono {
			max-width: 40vw;
			overflow: hidden;
			white-space: nowrap;
			text-overflow: ellipsis;
		}
	}
</style>
