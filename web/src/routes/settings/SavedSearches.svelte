<script lang="ts">
	import { onMount } from 'svelte';
	import { api, message } from '#lib/api.ts';
	import { searchURL } from '#lib/links.ts';
	import type { SavedSearch } from '#lib/types.ts';

	let notice = $state('');
	let saved = $state<SavedSearch[] | null>(null);
	let editing = $state('');
	let editName = $state('');
	let deleting = $state('');

	async function load() {
		saved = (await api.get<{ saved_searches: SavedSearch[] }>('/api/saved-searches')).saved_searches;
	}
	async function initialLoad() {
		notice = '';
		try {
			await load();
		} catch (e) {
			notice = message(e);
		}
	}
	onMount(initialLoad);

	/** Whether the edit was stored. */
	async function patch(s: SavedSearch, body: Record<string, unknown>): Promise<boolean> {
		notice = '';
		try {
			await api.patch(`/api/saved-searches/${s.id}`, body);
			await load();
			return true;
		} catch (e) {
			notice = message(e);
			return false;
		}
	}

	async function setAlert(s: SavedSearch, box: HTMLInputElement) {
		// Refused, the box goes back to what is stored.
		if (!(await patch(s, { alert: box.checked }))) box.checked = s.alert;
	}

	async function rename(e: SubmitEvent, s: SavedSearch) {
		e.preventDefault();
		const name = editName.trim();
		if (!name || name === s.name || (await patch(s, { name }))) editing = '';
	}

	async function remove(s: SavedSearch) {
		notice = '';
		try {
			await api.del(`/api/saved-searches/${s.id}`);
			deleting = '';
			await load();
		} catch (e) {
			notice = message(e);
		}
	}
</script>

<section class="panel" aria-label="Saved searches">
	{#if notice}<p class="error small" role="alert">{notice}</p>{/if}
	{#if !saved}
		{#if notice}
			<div><button class="btn" type="button" onclick={initialLoad}>Retry</button></div>
		{:else}
			<span class="muted small" role="status">Loading saved searches…</span>
		{/if}
	{:else if saved.length}
		<ul class="saved">
			{#each saved as s (s.id)}
				<li>
					{#if editing === s.id}
						<form class="rename" onsubmit={(e) => rename(e, s)}>
							<label class="sr-only" for="name-{s.id}">Name</label>
							<input id="name-{s.id}" class="input" bind:value={editName} required {@attach (el) => { el.focus(); el.select(); }} />
							<button class="btn btn-sm btn-primary" type="submit">Save</button>
							<button class="btn btn-sm" type="button" onclick={() => (editing = '')}>Cancel</button>
						</form>
					{:else}
						<div class="what">
							<a href={searchURL(s.query, s.view)}>{s.name}</a>
							<span class="mono muted q">{s.query || 'everything'}{s.view === 'hosts' ? ' · hosts' : ''}</span>
						</div>
					{/if}
					<label class="toggle" title="Send a message when an asset enters the result">
						<input type="checkbox" checked={s.alert} onchange={(e) => setAlert(s, e.currentTarget)} /> Alert
					</label>
					{#if deleting === s.id}
						<span class="confirm">
							Delete it?
							<button class="btn btn-sm danger" type="button" onclick={() => remove(s)}>Delete</button>
							<button class="btn btn-sm" type="button" onclick={() => (deleting = '')}>Keep</button>
						</span>
					{:else if editing !== s.id}
						<span class="actions">
							<button class="btn btn-sm" type="button" onclick={() => { editing = s.id; editName = s.name; deleting = ''; }}>Rename</button>
							<button class="btn btn-sm" type="button" onclick={() => { deleting = s.id; editing = ''; }}>Delete</button>
						</span>
					{/if}
				</li>
			{/each}
		</ul>
	{:else}
		<p class="muted small">No saved searches yet. Save a query from the <a href="/">Search</a> page.</p>
	{/if}
</section>

<style>
	.saved {
		list-style: none;
		margin: 0;
		padding: 0;
		display: flex;
		flex-direction: column;
	}
	.saved li {
		display: flex;
		gap: 12px;
		align-items: center;
		padding: 10px 0;
		border-top: 1px solid var(--line-soft);
		flex-wrap: wrap;
	}
	.saved li:first-child {
		border-top: 0;
		padding-top: 0;
	}
	.what {
		flex: 1 1 280px;
		min-width: 0;
		display: flex;
		flex-direction: column;
		gap: 2px;
	}
	.what a {
		overflow-wrap: anywhere;
		font-weight: 500;
		text-decoration: none;
	}
	.q {
		font-size: 12px;
		overflow: hidden;
		text-overflow: ellipsis;
		white-space: nowrap;
	}
	.rename {
		min-width: 0;
		align-items: center;
		flex: 1 1 280px;
		display: flex;
		gap: 8px;
	}
	.rename .input {
		flex: 1 1 auto;
	}
	.toggle {
		font-size: 12px;
		color: var(--muted);
		display: flex;
		gap: 6px;
		align-items: center;
	}
	.actions,
	.confirm {
		display: flex;
		gap: 6px;
		align-items: center;
		font-size: 13px;
	}
	.danger {
		background: var(--bad-bg);
		border-color: transparent;
		color: oklch(0.9 0.06 25);
	}
	@media (max-width: 520px) {
		.rename { flex-wrap: wrap; }
		.rename .input {
			flex-basis: 100%;
			font-size: 16px;
			height: 44px;
		}
		.btn, .toggle { min-height: 44px; }
		.saved li { justify-content: space-between; }
		.what { flex-basis: 100%; }
	}
</style>
