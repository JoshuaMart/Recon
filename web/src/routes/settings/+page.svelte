<script lang="ts">
	import { goto } from '$app/navigation';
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
	let notice = $state('');

	async function loadHealth() {
		try {
			// Not through api: it is public, and a 503 still has a body.
			health = await (await fetch('/api/health')).json();
		} catch {
			health = null;
		}
	}

	onMount(() => {
		api.get<Settings>('/api/settings').then(
			(s) => (settings = s),
			(e) => (notice = message(e))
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

<svelte:head><title>Settings · Recon</title></svelte:head>

<div class="page">
	<div class="page-head">
		<div>
			<h1>Settings</h1>
			<p>Saved searches are yours to edit. The rest is the config file, read only, as it is in effect.</p>
		</div>
		<button class="btn" type="button" onclick={logout}>Sign out</button>
	</div>
	{#if notice}<p class="error" role="alert">{notice}</p>{/if}

	<HealthTiles {health} {settings} />
	<SavedSearches bind:notice />
	<Notifications />

	{#if settings}
		<div class="groups">
			{#each allGroups(settings.config) as g (g.title)}
				<ConfigGroup group={g} config={settings.config} />
			{/each}
		</div>
		<p class="muted small foot">Version {health?.version ?? '—'}. Change a value in <code class="mono">config.yml</code> or a <code class="mono">RECON_*</code> variable, then restart.</p>
	{/if}
</div>

<style>
	.groups {
		display: grid;
		grid-template-columns: repeat(auto-fill, minmax(420px, 1fr));
		gap: 20px;
		align-items: start;
	}
	.foot {
		margin-top: -4px;
	}
	@media (max-width: 520px) {
		.groups {
			grid-template-columns: 1fr;
		}
	}
</style>
