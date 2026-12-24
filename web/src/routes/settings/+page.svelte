<script lang="ts">
	import { goto } from '$app/navigation';
	import { page } from '$app/state';
	import { onMount } from 'svelte';
	import { api, message } from '#lib/api.ts';
	import { allGroups } from '#lib/config.ts';
	import type { Health, Settings } from '#lib/types.ts';
	import ConfigGroup from './ConfigGroup.svelte';
	import HealthTiles from './HealthTiles.svelte';
	import Notifications from './Notifications.svelte';
	import SavedSearches from './SavedSearches.svelte';

	let settings = $state<Settings | null>(null);
	let health = $state<Health | null>(null);
	let loadError = $state('');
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

	onMount(() => {
		api.get<Settings>('/api/settings').then(
			(s) => (settings = s),
			(e) => (loadError = message(e))
		);
		loadHealth();
		const t = setInterval(loadHealth, 30_000);
		return () => clearInterval(t);
	});

	async function logout() {
		await api.del('/api/session');
		await goto('/login');
	}
</script>

<svelte:head><title>{current.label} · Settings · Recon</title></svelte:head>

<div class="page">
	<div class="page-head">
		<h1>Settings</h1>
		<button class="btn" type="button" onclick={logout}>
			<svg viewBox="0 0 24 24" aria-hidden="true">
				<path d="M10 4H4v16h6M9 12h12m-5-5 5 5-5 5" />
			</svg>
			Sign out
		</button>
	</div>
	<div class="layout">
		<nav aria-label="Settings">
			{#each sections as section (section.id)}
				<a href={section.id === 'overview' ? '/settings' : '/settings?section=' + section.id}
					aria-current={section === current ? 'page' : undefined}>
					<svg viewBox="0 0 24 24" aria-hidden="true"><path d={section.icon} /></svg>
					{section.label}
				</a>
			{/each}
		</nav>

		<div class="content">
			<div class="heading">
				<h2>{current.label}</h2>
				{#if current.id === 'overview' && health?.version}
					<span class="small muted mono">Version {health.version}</span>
				{:else if current.id === 'config'}
					<span class="badge">Read only</span>
				{/if}
			</div>
			{#if loadError && (current.id === 'overview' || current.id === 'config')}
				<p class="error" role="alert">{loadError}</p>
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
				<p class="hint muted">
					Edit <code class="mono">config.yml</code> or a <code class="mono">RECON_*</code>
					environment variable, then restart Recon to apply changes.
				</p>
				{#if settings}
					<div class="groups">
						{#each allGroups(settings.config) as group (group.title)}
							<ConfigGroup {group} config={settings.config} />
						{/each}
					</div>
				{:else if !loadError}
					<p class="muted" role="status">Loading configuration…</p>
				{/if}
			</div>
		</div>
	</div>
</div>

<style>
	.page {
		max-width: 1160px;
		gap: 28px;
	}
	.page-head {
		align-items: center;
		padding-bottom: 20px;
		border-bottom: 1px solid var(--line);
	}
	h1 {
		font-size: 28px;
		letter-spacing: -.03em;
	}
	.layout {
		display: grid;
		grid-template-columns: 220px minmax(0, 1fr);
		gap: clamp(24px, 5vw, 72px);
		align-items: start;
	}
	nav {
		position: sticky;
		top: 24px;
		display: grid;
		gap: 4px;
	}
	a {
		display: flex;
		align-items: center;
		gap: 12px;
		padding: 11px 14px;
		text-decoration: none;
		color: var(--muted);
		font-weight: 500;
		border-radius: 8px;
	}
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
	a:hover {
		background: var(--control);
		color: var(--text-strong);
	}
	a[aria-current] {
		color: var(--accent-text);
		background: var(--accent-soft);
	}
	.heading {
		min-height: 42px;
		display: flex;
		align-items: center;
		justify-content: space-between;
		flex-wrap: wrap;
		gap: 8px;
		margin-bottom: 14px;
	}
	h2 {
		font-size: 20px;
		font-weight: 600;
		letter-spacing: -.02em;
	}
	.hint {
		font-size: 13px;
		margin: -6px 0 20px;
	}
	.groups {
		display: grid;
		grid-template-columns: minmax(0, 1fr);
		gap: 10px;
	}
	@media (max-width: 800px) {
		.page, .layout { gap: 18px; }
		.page-head { padding-bottom: 14px; }
		.layout { grid-template-columns: minmax(0, 1fr); }
		nav {
			position: static;
			grid-template-columns: repeat(2, minmax(0, 1fr));
		}
		a {
			font-size: 13px;
			padding: 10px 6px;
			gap: 7px;
		}
		.heading { margin-bottom: 8px; }
	}
	@media (max-width: 350px) {
		a { font-size: 12px; }
		nav svg { display: none; }
	}
</style>
