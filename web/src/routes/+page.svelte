<script lang="ts">
	import { goto } from '$app/navigation';
	import { page } from '$app/state';
	import { onMount } from 'svelte';
	import { api, type ApiError, refusal } from '#lib/api.ts';
	import { count } from '#lib/format.ts';
	import { qs, searchURL } from '#lib/links.ts';
	import { filters, programOptions } from '#lib/filters.ts';
	import { clear, correct, terms } from '#lib/query.ts';
	import type { FacetValue, Page, Program, Row } from '#lib/types.ts';
	import More from '#lib/components/More.svelte';
	import QueryFilters from '#lib/components/QueryFilters.svelte';
	import QueryBar from './QueryBar.svelte';
	import Results from './Results.svelte';
	import ViewControls from './ViewControls.svelte';

	const q = $derived(page.url.searchParams.get('q') ?? '');
	const view = $derived(page.url.searchParams.get('view') === 'hosts' ? 'hosts' : 'services');
	const layout = $derived(page.url.searchParams.get('layout') === 'grid' ? 'grid' : 'list');

	let rows = $state<Row[]>([]);
	let next = $state<string | undefined>();
	let facets = $state<Record<string, FacetValue[]>>({});
	let programs = $state<Program[]>([]);
	let error = $state<ApiError | null>(null);
	let loading = $state(false);
	let results: HTMLElement;
	// Only the answer to the latest search is shown.
	let ticket = 0;
	let counting = 0;

	function nav(to: { q?: string; view?: string; layout?: string }) {
		const p = { q, view, layout, ...to };
		goto(searchURL(p.q, p.view, p.layout), { reset: false });
	}

	async function search(q: string, view: string) {
		const t = ++ticket;
		loading = true;
		error = null;
		try {
			const res = await api.get<Page>('/api/search' + qs({ q, view }));
			if (t !== ticket) return;
			rows = res.rows;
			next = res.next;
			results.scrollTop = 0;
		} catch (e) {
			if (t !== ticket) return;
			error = refusal(e);
			rows = [];
			next = undefined;
		} finally {
			if (t === ticket) loading = false;
		}
	}

	/** The values of the filters. One in use is counted without its own values:
	 * counted with them, the others it could also keep would not be listed. */
	async function loadFacets(q: string, view: string) {
		const t = ++counting;
		const get = async (q: string) => (await api.get<{ facets: Record<string, FacetValue[]> }>('/api/search/facets' + qs({ q, view }))).facets;
		try {
			const used = filters.map((f) => ({ facet: f.facet, q: clear(q, f.field) })).filter((f) => f.q !== terms(q).join(' '));
			const [all, ...own] = await Promise.all([get(q), ...used.map((f) => get(f.q))]);
			if (t !== counting) return;
			facets = { ...all, ...Object.fromEntries(used.map((f, i) => [f.facet, own[i][f.facet]])) };
		} catch {
			// The search says what is wrong with the query. The filters keep what is picked.
			if (t === counting) facets = {};
		}
	}

	$effect(() => {
		search(q, view);
		loadFacets(q, view);
	});

	async function loadMore() {
		const t = ticket;
		const res = await api.get<Page>('/api/search' + qs({ q, view, cursor: next }));
		// A page of the previous query is dropped.
		if (t !== ticket) return;
		rows = [...rows, ...res.rows];
		next = res.next;
	}

	onMount(async () => {
		programs = (await api.get<{ programs: Program[] }>('/api/programs')).programs;
	});

	const menus = $derived(
		filters.map((filter) => {
			const counted = facets[filter.facet] ?? [];
			return { filter, options: filter.facet === 'programs' ? programOptions(programs, counted) : counted };
		})
	);
	const found = $derived(error ? '' : count(rows.length) + (next ? '+' : ''));
	const suggested = $derived(error?.body.suggest && error.body.field ? correct(q, error.body.field, error.body.suggest) : '');
</script>

<svelte:head><title>{q ? q + ' · ' : ''}Search · Recon</title></svelte:head>

<div class="page wide fill search">
	<section aria-label="Query" class="query-area">
		<QueryBar {q} {view} {nav} />
		<QueryFilters {q} {menus} {nav} />
		<ViewControls {view} {layout} {loading} {found} {nav} />
	</section>

	{#if error}
		<div class="error" role="alert">
			{error.message}
			{#if suggested}
				· <a href={searchURL(suggested, view)}>Did you mean <span class="mono">{error.body.suggest}</span>?</a>
			{/if}
		</div>
	{/if}

	<section aria-label="Results" class="results" class:dim={loading} bind:this={results}>
		{#if !loading && !error && rows.length === 0}
			<div class="empty">
				<p>Nothing matches{q ? ' this search' : ' yet'}.</p>
				{#if q}
					<button class="btn" type="button" onclick={() => nav({ q: '' })}>Clear all</button>
					{#if view === 'services'}<button class="btn" type="button" onclick={() => nav({ view: 'hosts' })}>Try the hosts view</button>{/if}
				{/if}
			</div>
		{/if}
		<Results {rows} {layout} {view} />
		{#if next && !loading}<More onmore={loadMore} />{/if}
	</section>
</div>

<style>
	.search {
		padding-top: 20px;
		gap: 12px;
	}
	.query-area {
		display: flex;
		flex-direction: column;
		gap: 12px;
	}
	.results {
		position: relative;
		min-width: 0;
		/* The results lay themselves out by the width they have. */
		container-type: inline-size;
	}
	.results.dim {
		opacity: 0.6;
	}
	.empty p {
		margin: 0 0 14px;
	}
	@media (min-width: 721px) {
		.results {
			flex: 1 1 auto;
			min-height: 0;
			overflow-y: auto;
			overscroll-behavior: contain;
			scrollbar-width: thin;
			padding-bottom: 32px;
		}
	}
</style>
