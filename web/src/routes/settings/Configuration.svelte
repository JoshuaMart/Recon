<script lang="ts">
	import { MediaQuery } from 'svelte/reactivity';
	import { allGroups, find } from '#lib/config.ts';
	import { plural } from '#lib/format.ts';
	import type { Settings } from '#lib/types.ts';
	import ConfigGroup from './ConfigGroup.svelte';

	let { settings }: { settings: Settings } = $props();

	let text = $state('');
	let changedOnly = $state(false);
	let picked = $state<boolean | null>(null);
	// The names the owner writes: a stack gives variables, and no file.
	const variables = $derived(picked ?? Object.values(settings.sources).includes('environment'));

	const all = $derived(allGroups(settings.config));
	const shown = $derived(find(all, settings, text, changedOnly));
	const size = (changed: boolean) => find(all, settings, text, changed).reduce((n, g) => n + g.rows.length, 0);

	// Read at a glance where there is room, folded where it would be a long scroll.
	const wide = new MediaQuery('(min-width: 981px)');
	let opened = $state<Record<string, boolean>>({});
	// What a filter leaves is what was looked for: open, whatever was folded before.
	let found = $state<Record<string, boolean>>({});
	const filtered = $derived(changedOnly || text.trim() !== '');
	const isOpen = (title: string) => (filtered ? (found[title] ?? true) : (opened[title] ?? wide.current));
	const allOpen = $derived(shown.every((g) => isOpen(g.title)));

	function setOpen(title: string, open: boolean) {
		// The browser also tells of a group it was asked to open: only the owner's choice is kept.
		if (open !== isOpen(title)) (filtered ? found : opened)[title] = open;
	}

	function toggleAll() {
		const to = !allOpen;
		for (const g of shown) setOpen(g.title, to);
	}

	function clear() {
		text = '';
		changedOnly = false;
		found = {};
	}
</script>

{#if settings.ignored.length}
	<section class="ignored" aria-labelledby="ignored">
		<h3 id="ignored">{settings.ignored.length} {plural(settings.ignored.length, 'name')} ignored</h3>
		<p>Recon has no such {plural(settings.ignored.length, 'setting')}. Check the spelling.</p>
		<ul>
			{#each settings.ignored as { name, source } (source + name)}
				<li><code class="mono">{name}</code> in the {source}</li>
			{/each}
		</ul>
	</section>
{/if}

<div class="toolbar">
	<label class="sr-only" for="find">Find a setting</label>
	<input id="find" class="input find" type="search" placeholder="Find a setting" bind:value={text} oninput={() => (found = {})} />
	<div role="group" aria-label="Filter" class="seg-group">
		{#each [false, true] as changed (changed)}
			<button class="seg" type="button" aria-pressed={changedOnly === changed} onclick={() => { changedOnly = changed; found = {}; }}>
				{changed ? 'Changed' : 'All'} <span class="num">{size(changed)}</span>
			</button>
		{/each}
	</div>
	<div role="group" aria-label="Names shown" class="seg-group">
		{#each [true, false] as on (on)}
			<button class="seg" type="button" aria-pressed={variables === on} onclick={() => (picked = on)}>{on ? 'Variables' : 'File keys'}</button>
		{/each}
	</div>
	{#if shown.length}
		<button class="btn btn-sm" type="button" onclick={toggleAll}>{allOpen ? 'Collapse all' : 'Expand all'}</button>
	{/if}
</div>

{#if shown.length}
	<div class="groups">
		{#each shown as group (group.title)}
			<ConfigGroup {group} values={settings} {variables} bind:open={() => isOpen(group.title), (v) => setOpen(group.title, v)} />
		{/each}
	</div>
{:else}
	<div class="empty">
		<p>No setting matches.</p>
		<button class="btn" type="button" onclick={clear}>Clear the filters</button>
	</div>
{/if}

<style>
	.toolbar { margin-bottom: 20px; }
	.find { width: 280px; }
	.toolbar .btn { margin-left: auto; }
	/* A row lays itself out by the room it has, the menu beside it or not. */
	.groups {
		container-type: inline-size;
		display: flex;
		flex-direction: column;
		gap: 16px;
	}
	.ignored {
		padding: 12px 14px;
		margin-bottom: 16px;
		border-radius: 8px;
		background: var(--warn-bg);
		color: var(--warn);
		font-size: 14px;
	}
	.ignored h3 {
		font-size: 14px;
		font-weight: 600;
	}
	.ignored p { margin: 4px 0 0; }
	.ignored ul {
		margin: 6px 0 0;
		padding-left: 18px;
		overflow-wrap: anywhere;
	}
	.ignored code { font-variant-ligatures: none; }
	/* Every group open is several screens: finding a setting stays at hand. */
	@media (min-width: 981px) {
		.toolbar {
			position: sticky;
			top: 0;
			z-index: 2;
			margin: 0 0 8px;
			padding: 12px 0;
			background: var(--bg);
		}
	}
	@media (max-width: 980px) {
		.toolbar .btn { height: 44px; }
	}
	@media (max-width: 720px) {
		.find {
			width: 100%;
			height: 44px;
			font-size: 16px;
		}
	}
</style>
