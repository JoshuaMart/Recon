<script lang="ts">
	import { goto } from '$app/navigation';
	import { page } from '$app/state';
	import { onMount } from 'svelte';
	import { api, type ApiError, message, refusal } from '#lib/api.ts';
	import { changeKinds } from '#lib/change.ts';
	import { changeFilter, programFilter, programOptions } from '#lib/filters.ts';
	import { count, label, plural } from '#lib/format.ts';
	import { qs } from '#lib/links.ts';
	import type { Change, Program } from '#lib/types.ts';
	import { refreshUnseen, unseen } from '#lib/unseen.svelte.ts';
	import More from '#lib/components/More.svelte';
	import QueryFilters from '#lib/components/QueryFilters.svelte';
	import QueryInput from '#lib/components/QueryInput.svelte';
	import Feed from './Feed.svelte';

	interface FeedPage {
		query: string;
		changes: Change[];
		next?: string;
	}

	const q = $derived(page.url.searchParams.get('q') ?? '');
	const view = $derived(page.url.searchParams.get('view') === 'all' ? 'all' : 'unseen');
	const run = $derived(page.url.searchParams.get('run') ?? '');

	let changes = $state<Change[]>([]);
	let next = $state<string | undefined>();
	let programs = $state<Program[]>([]);
	let loaded = $state(false);
	let error = $state<ApiError | null>(null);
	let notice = $state('');
	let marking = $state(false);
	// Only the answer to the latest read is shown: a slow one for the previous
	// query is dropped.
	let ticket = 0;

	function nav(params: { q?: string; view?: string; run?: string }) {
		const p = { q, view, run, ...params };
		goto('/changes' + qs({ q: p.q, view: p.view === 'unseen' ? '' : p.view, run: p.run }), { reset: false });
	}

	async function load() {
		const t = ++ticket;
		loaded = false;
		error = null;
		try {
			const r = await api.get<FeedPage>('/api/changes' + qs({ q, view, run }));
			if (t !== ticket) return;
			changes = r.changes;
			next = r.next;
		} catch (e) {
			if (t !== ticket) return;
			error = refusal(e);
			changes = [];
			next = undefined;
		} finally {
			if (t === ticket) loaded = true;
		}
	}

	async function loadMore() {
		const t = ticket;
		const r = await api.get<FeedPage>('/api/changes' + qs({ q, view, run, cursor: next }));
		if (t !== ticket) return;
		changes = [...changes, ...r.changes];
		next = r.next;
	}

	async function markSeen() {
		marking = true;
		notice = '';
		try {
			const r = await api.post<{ assets: number }>('/api/changes/seen', { q, run });
			notice = `${count(r.assets)} ${plural(r.assets, 'asset')} marked as seen.`;
			await Promise.all([load(), refreshUnseen()]);
		} catch (e) {
			notice = message(e);
		} finally {
			marking = false;
		}
	}

	const kinds = changeKinds.map((value) => ({ value, label: label(value) }));
	const menus = $derived([
		{ filter: changeFilter, options: kinds },
		{ filter: programFilter, options: programOptions(programs) }
	]);
	// The feed's own field, which the search refuses.
	const extra = [{ name: 'change', doc: 'the kind of change', example: 'change:port_opened,tech_version_changed' }];

	onMount(() => {
		api.get<{ programs: Program[] }>('/api/programs').then((r) => (programs = r.programs));
	});

	$effect(() => {
		void q;
		void view;
		void run;
		load();
	});
</script>

<svelte:head><title>Changes · Recon</title></svelte:head>

<div class="page wide fill">
	<div class="page-head">
		<div>
			<h1>Changes</h1>
			<p>What moved, newest first. Opening an asset marks its changes as seen.</p>
		</div>
		<div class="toolbar">
			{#if view === 'unseen' && changes.length}
				<!-- Every page of them, not only the rows loaded. -->
				<button class="btn" type="button" onclick={markSeen} disabled={marking}>
					{marking ? 'Marking…' : q || run ? 'Mark all that match as seen' : 'Mark all as seen'}
				</button>
			{/if}
			<div role="group" aria-label="View" class="seg-group">
				<button class="seg" type="button" aria-pressed={view === 'unseen'} onclick={() => nav({ view: 'unseen' })}>
					<!-- The global count: shown only when nothing narrows the feed. -->
					Unseen{#if unseen.count && !q && !run}<span class="num">{unseen.count}{unseen.capped ? '+' : ''}</span>{/if}
				</button>
				<button class="seg" type="button" aria-pressed={view === 'all'} onclick={() => nav({ view: 'all' })}>All</button>
			</div>
		</div>
	</div>

	{#if run}
		<p class="notice run">
			The changes one run caused. <a href="/runs/{run}">Open the run</a> ·
			<button type="button" class="link" onclick={() => nav({ run: '' })}>Show every run</button>
		</p>
	{/if}

	<div class="narrow">
		<QueryInput {q} context={view + run} label="Filter changes" placeholder="tech:wordpress -change:render_changed" {extra} onsearch={(q) => nav({ q })} />
		<QueryFilters {q} {menus} {nav} />
	</div>
	{#if error}<p class="error" role="alert">{error.message}</p>{/if}
	{#if notice}<p class="notice" role="status">{notice}</p>{/if}

	{#if changes.length}
		<Feed {changes} mark={view === 'all'}>
			{#snippet more()}
				{#if next && loaded}<More onmore={loadMore} />{/if}
			{/snippet}
		</Feed>
	{:else if !loaded}
		<p class="empty" role="status">Loading…</p>
	{:else if !error}
		<div class="empty">
			<p>{view === 'unseen' ? 'Nothing unseen' : 'No change'}{q || run ? ' for this filter' : view === 'unseen' ? '. You are up to date' : ' yet'}.</p>
			{#if q}<button class="btn" type="button" onclick={() => nav({ q: '' })}>Clear all</button>{/if}
			{#if view === 'unseen'}<button class="btn" type="button" onclick={() => nav({ view: 'all' })}>Show the changes already seen</button>{/if}
		</div>
	{/if}
</div>

<style>
	.page,
	.narrow {
		gap: 12px;
	}
	.narrow {
		display: flex;
		flex-direction: column;
	}
	.empty p {
		margin: 0 0 14px;
	}
	.link {
		font: inherit;
		border: 0;
		background: none;
		padding: 0;
		color: var(--accent-text);
		cursor: pointer;
		text-decoration: underline;
	}
	.run {
		margin: 0;
	}
</style>
