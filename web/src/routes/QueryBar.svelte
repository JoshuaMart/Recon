<script lang="ts">
	import { onMount } from 'svelte';
	import { api, message } from '#lib/api.ts';
	import { qs } from '#lib/links.ts';
	import type { SavedSearch } from '#lib/types.ts';

	let { q, view, nav }: { q: string; view: string; nav: (to: { q?: string; view?: string }) => void } = $props();

	let draft = $state('');
	let saved = $state<SavedSearch[]>([]);
	let saving = $state(false);
	let saveName = $state('');
	let saveError = $state('');
	let input: HTMLInputElement;

	$effect(() => {
		// A search that changed, even by its view only, replaces what was being typed.
		void view;
		draft = q;
	});

	onMount(loadSaved);

	/** Starts a term on a field, for its value to be typed. */
	export function start(field: string) {
		draft = (draft ? draft + ' ' : '') + field + ':';
		input.focus();
	}

	function onkeydown(e: KeyboardEvent) {
		const t = e.target as HTMLElement;
		if (e.key === '/' && !['INPUT', 'TEXTAREA', 'SELECT'].includes(t.tagName)) {
			e.preventDefault();
			input.focus();
			input.select();
		}
	}

	function submit(e: SubmitEvent) {
		e.preventDefault();
		nav({ q: draft.trim() });
	}

	async function loadSaved() {
		saved = (await api.get<{ saved_searches: SavedSearch[] }>('/api/saved-searches')).saved_searches;
	}

	async function save(e: SubmitEvent) {
		e.preventDefault();
		saveError = '';
		try {
			await api.post('/api/saved-searches', { name: saveName, query: q, view });
			saving = false;
			saveName = '';
			await loadSaved();
		} catch (err) {
			saveError = message(err);
		}
	}

	const savedMatch = $derived(saved.find((s) => s.query === q && s.view === view));
	const exportURL = (format: string) => '/api/search/export' + qs({ q, view, format });
</script>

<svelte:window {onkeydown} />

<div class="query-row">
	<form class="query" onsubmit={submit} role="search">
		<label for="q" class="sr-only">Query</label>
		<svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true"
			><circle cx="11" cy="11" r="7" /><path d="m20 20-3.5-3.5" stroke-linecap="round" /></svg
		>
		<input
			id="q"
			bind:this={input}
			bind:value={draft}
			spellcheck="false"
			autocomplete="off"
			autocapitalize="off"
			placeholder="tech:nginx@<1.25 status:2xx -cdn:*"
		/>
		<kbd aria-hidden="true">/</kbd>
	</form>
	<div class="actions">
		{#if saved.length}
			<label class="sr-only" for="saved">Saved searches</label>
			<select
				id="saved"
				class="select"
				value={savedMatch?.id ?? ''}
				onchange={(e) => {
					const s = saved.find((x) => x.id === e.currentTarget.value);
					if (s) nav({ q: s.query, view: s.view });
				}}
			>
				<option value="">Saved searches</option>
				{#each saved as s (s.id)}<option value={s.id}>{s.name}</option>{/each}
			</select>
		{/if}
		<button class="btn" type="button" onclick={() => (saving = !saving)} disabled={!!savedMatch} aria-expanded={saving}>
			{savedMatch ? 'Saved' : 'Save search'}
		</button>
		<details class="menu">
			<summary class="btn">Export</summary>
			<div class="menu-list">
				<a href={exportURL('urls')} download="urls.txt">URLs</a>
				<a href={exportURL('hosts')} download="hosts.txt">Hosts</a>
				<a href={exportURL('csv')} download="results.csv">CSV</a>
				<a href={exportURL('json')} download="results.ndjson">JSON lines</a>
			</div>
		</details>
	</div>
</div>

{#if saving}
	<form class="save" onsubmit={save}>
		<label for="save-name">Name</label>
		<input id="save-name" class="input" bind:value={saveName} required {@attach (el) => el.focus()} />
		<button class="btn btn-primary" type="submit" disabled={!saveName.trim()}>Save</button>
		<button class="btn" type="button" onclick={() => (saving = false)}>Cancel</button>
		{#if saveError}<span class="error">{saveError}</span>{/if}
	</form>
{/if}

<style>
	.query-row {
		display: flex;
		gap: 12px;
		flex-wrap: wrap;
		align-items: center;
	}
	.query {
		flex: 999 1 520px;
		min-width: 0;
		display: flex;
		align-items: center;
		gap: 10px;
		height: 44px;
		padding: 0 12px;
		border-radius: 10px;
		background: var(--raised);
		border: 1px solid oklch(0.34 0.008 260);
		color: var(--faint);
	}
	.query:focus-within {
		border-color: var(--accent);
	}
	.query input {
		flex: 1 1 auto;
		min-width: 0;
		height: 100%;
		border: 0;
		outline: 0;
		background: transparent;
		color: var(--text-strong);
		font-family: var(--mono);
		font-size: 14px;
	}
	.query input::placeholder {
		color: var(--faint);
	}
	kbd {
		font-family: var(--mono);
		font-size: 11px;
		color: var(--faint);
		border: 1px solid oklch(0.34 0.008 260);
		border-radius: 4px;
		padding: 1px 5px;
	}
	.actions {
		display: flex;
		gap: 8px;
		flex-wrap: wrap;
		align-items: center;
	}
	.menu {
		position: relative;
	}
	.menu summary {
		list-style: none;
	}
	.menu summary::-webkit-details-marker {
		display: none;
	}
	.menu-list {
		position: absolute;
		right: 0;
		top: calc(100% + 6px);
		z-index: 10;
		min-width: 160px;
		padding: 4px;
		border-radius: 10px;
		background: var(--raised);
		box-shadow: var(--shadow);
		display: flex;
		flex-direction: column;
	}
	.menu-list a {
		padding: 8px 10px;
		border-radius: 6px;
		color: var(--text);
		text-decoration: none;
		font-size: 13px;
	}
	.save {
		display: flex;
		gap: 8px;
		align-items: center;
		flex-wrap: wrap;
	}
	.save label {
		font-size: 13px;
		color: var(--muted);
	}
	@media (hover: hover) {
		.menu-list a:hover {
			background: var(--control);
		}
	}
</style>
