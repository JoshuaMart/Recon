<script lang="ts">
	import { onMount } from 'svelte';
	import { api, message } from '#lib/api.ts';
	import { qs } from '#lib/links.ts';
	import type { SavedSearch } from '#lib/types.ts';
	import Popover from '#lib/components/Popover.svelte';
	import QueryInput from '#lib/components/QueryInput.svelte';

	let { q, view, nav }: { q: string; view: string; nav: (to: { q?: string; view?: string }) => void } = $props();

	let saved = $state<SavedSearch[]>([]);
	let saveName = $state('');
	let saveError = $state('');

	onMount(loadSaved);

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

<div class="query-row">
	<QueryInput {q} context={view} label="Query" onsearch={(q) => nav({ q })} />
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
		.query-row > :global(.query) {
			flex-basis: 100%;
		}
		.save .input {
			font-size: 16px;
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
