<script lang="ts">
	import { onMount } from 'svelte';
	import { api, message } from '#lib/api.ts';
	import { qs } from '#lib/links.ts';
	import type { SavedSearch } from '#lib/types.ts';
	import Popover from '#lib/components/Popover.svelte';

	interface Field {
		name: string;
		doc: string;
		example: string;
	}

	let { q, view, nav }: { q: string; view: string; nav: (to: { q?: string; view?: string }) => void } = $props();

	let draft = $state('');
	let saved = $state<SavedSearch[]>([]);
	let fields = $state<Field[]>([]);
	let saveName = $state('');
	let saveError = $state('');
	let input: HTMLInputElement;

	$effect(() => {
		// A search that changed, even by its view only, replaces what was being typed.
		void view;
		draft = q;
	});

	onMount(() => {
		loadSaved();
		api.get<{ fields: Field[] }>('/api/search/fields').then((r) => (fields = r.fields));
	});

	/** Starts a term on a field, for its value to be typed. */
	function start(field: string) {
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
			saveName = '';
			await loadSaved();
		} catch (err) {
			saveError = message(err);
		}
	}

	const savedMatch = $derived(saved.find((s) => s.query === q && s.view === view));
	const exports = [
		['urls', 'urls.txt', 'URLs'],
		['hosts', 'hosts.txt', 'Hosts'],
		['csv', 'results.csv', 'CSV'],
		['json', 'results.ndjson', 'JSON lines']
	];
	const exportURL = (format: string) => '/api/search/export' + qs({ q, view, format });
</script>

<svelte:window {onkeydown} />

<div class="query-row">
	<div class="query">
		<form onsubmit={submit} role="search">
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
				enterkeyhint="search"
				placeholder="tech:nginx@<1.25 status:2xx -cdn:*"
			/>
		</form>
		{#if draft.trim() !== q}
			<span class="hint small"><kbd>Enter</kbd> to search</span>
		{:else if !draft}
			<kbd class="slash" aria-hidden="true">/</kbd>
		{/if}
		<Popover label="Fields" width={960} class="btn btn-sm">
			{#snippet trigger()}Fields{/snippet}
			{#snippet children(close)}
				<ul class="menu fields">
					{#each fields as f (f.name)}
						<li>
							<button type="button" class="item field" title={f.example} onclick={() => { close(); start(f.name); }}>
								<span class="mono">{f.name}</span>
								<span class="muted small">{f.doc}</span>
							</button>
						</li>
					{/each}
				</ul>
			{/snippet}
		</Popover>
	</div>
	<div class="actions">
		<Popover label="Saved searches" width={360} class="btn saved-trigger">
			{#snippet trigger()}
				<svg width="14" height="14" viewBox="0 0 24 24" fill={savedMatch ? 'currentColor' : 'none'} stroke="currentColor" stroke-width="2" stroke-linejoin="round" aria-hidden="true"><path d="M6 21V4h12v17l-6-4.5z" /></svg>
				<span class="saved-name">{savedMatch?.name ?? 'Saved searches'}</span>
			{/snippet}
			{#snippet children(close)}
				{#if !savedMatch}
					<form class="save" onsubmit={save}>
						<label for="save-name">Save this search</label>
						<div>
							<input id="save-name" class="input" placeholder="Name" bind:value={saveName} required />
							<button class="btn btn-primary" type="submit" disabled={!saveName.trim()}>Save</button>
						</div>
						{#if saveError}<p class="error small" role="alert">{saveError}</p>{/if}
					</form>
				{/if}
				<ul class="menu">
					{#each saved as s (s.id)}
						<li>
							<button type="button" class="item stacked" aria-pressed={s === savedMatch} onclick={() => { close(); nav({ q: s.query, view: s.view }); }}>
								<span class="cut">{s.name}</span>
								<span class="mono muted small cut">{s.query || 'everything'}{s.view === 'hosts' ? ' · hosts' : ''}</span>
							</button>
						</li>
					{/each}
				</ul>
				<a class="manage small" href="/settings?section=saved">Rename, delete or set alerts</a>
			{/snippet}
		</Popover>
		<Popover label="Export" width={180}>
			{#snippet trigger()}Export{/snippet}
			{#snippet children(close)}
				<ul class="menu">
					{#each exports as [format, file, name] (format)}
						<li><a class="item" href={exportURL(format)} download={file} onclick={close}>{name}</a></li>
					{/each}
				</ul>
			{/snippet}
		</Popover>
	</div>
</div>

<style>
	.query-row {
		display: flex;
		gap: 8px;
		align-items: center;
	}
	.query {
		flex: 1 1 auto;
		min-width: 0;
		display: flex;
		align-items: center;
		gap: 10px;
		height: 44px;
		padding: 0 8px 0 12px;
		border-radius: 10px;
		background: var(--raised);
		border: 1px solid oklch(0.34 0.008 260);
		color: var(--faint);
	}
	.query:has(input:focus) {
		border-color: var(--accent);
	}
	.query form {
		flex: 1 1 auto;
		min-width: 0;
		height: 100%;
		display: flex;
		align-items: center;
		gap: 10px;
	}
	.query svg {
		flex: none;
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
	.hint {
		flex: none;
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
		flex: none;
		display: flex;
		gap: 8px;
	}
	.actions :global(.btn) {
		height: 44px;
		border-radius: 10px;
	}
	.saved-name {
		max-width: 220px;
		line-height: 1.4;
	}
	.saved-name,
	.cut {
		overflow: hidden;
		text-overflow: ellipsis;
		white-space: nowrap;
	}
	.menu {
		list-style: none;
		margin: 0;
		padding: 0;
	}
	.item {
		width: 100%;
		display: flex;
		align-items: center;
		min-height: 34px;
		padding: 5px 10px;
		border: 0;
		border-radius: 8px;
		background: none;
		color: var(--text);
		font: inherit;
		font-size: 13px;
		text-align: start;
		text-decoration: none;
		cursor: pointer;
	}
	.item[aria-pressed='true'] {
		background: var(--accent-soft);
	}
	.stacked {
		flex-direction: column;
		align-items: stretch;
		gap: 1px;
	}
	/* All of them at once where there is room, read down each column. */
	.fields {
		columns: 3 270px;
		column-gap: 8px;
	}
	.fields li {
		break-inside: avoid;
	}
	.field {
		display: grid;
		grid-template-columns: 96px minmax(0, 1fr);
		gap: 10px;
	}
	.save {
		display: flex;
		flex-direction: column;
		gap: 6px;
		padding: 6px 8px 12px;
		margin-bottom: 6px;
		border-bottom: 1px solid var(--line);
	}
	.save label {
		font-size: 12px;
		color: var(--muted);
	}
	.save div {
		display: flex;
		gap: 8px;
	}
	.save .input {
		flex: 1 1 auto;
	}
	.save .btn {
		height: 34px;
	}
	.manage {
		display: block;
		padding: 10px;
	}
	@media (hover: hover) {
		.item:not([aria-pressed='true']):hover {
			background: var(--control-hover);
		}
	}
	@media (max-width: 720px) {
		.query-row {
			flex-wrap: wrap;
		}
		.query {
			flex-basis: 100%;
		}
		.query input,
		.save .input {
			font-size: 16px;
		}
		.hint,
		.slash {
			display: none;
		}
		.actions {
			max-width: 100%;
		}
		.actions :global(.btn) {
			height: 40px;
		}
		.item {
			min-height: 44px;
		}
	}
</style>
