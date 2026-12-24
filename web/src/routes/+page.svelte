<script lang="ts">
	import { goto } from '$app/navigation';
	import { page } from '$app/state';
	import { onMount } from 'svelte';
	import { api, type ApiError, refusal } from '#lib/api.ts';
	import { count } from '#lib/format.ts';
	import { qs, searchURL } from '#lib/links.ts';
	import { correct } from '#lib/query.ts';
	import type { FacetValue, Page, Program, Row } from '#lib/types.ts';
	import More from '#lib/components/More.svelte';
	import Facets from './Facets.svelte';
	import QueryBar from './QueryBar.svelte';
	import QueryFields from './QueryFields.svelte';
	import QueryTerms from './QueryTerms.svelte';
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
	let bar: QueryBar;
	// Only the answer to the latest search is shown.
	let ticket = 0;

	function nav(to: { q?: string; view?: string; layout?: string }) {
		const p = { q, view, layout, ...to };
		goto(searchURL(p.q, p.view, p.layout), { reset: false });
	}

	async function search(query: string) {
		const t = ++ticket;
		loading = true;
		error = null;
		try {
			const [res, f] = await Promise.all([
				api.get<Page>('/api/search' + query),
				api.get<{ facets: Record<string, FacetValue[]> }>('/api/search/facets' + query)
			]);
			if (t !== ticket) return;
			rows = res.rows;
			next = res.next;
			facets = f.facets;
		} catch (e) {
			if (t !== ticket) return;
			error = refusal(e);
			rows = [];
			next = undefined;
			facets = {};
		} finally {
			if (t === ticket) loading = false;
		}
	}

	$effect(() => {
		search(qs({ q, view }));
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

	const found = $derived(error ? '' : count(rows.length) + (next ? '+' : ''));
	const suggested = $derived(error?.body.suggest && error.body.field ? correct(q, error.body.field, error.body.suggest) : '');
</script>

<svelte:head><title>{q ? q + ' · ' : ''}Search · Recon</title></svelte:head>

<div class="page search">
	<section aria-label="Query" class="query-area">
		<QueryBar bind:this={bar} {q} {view} {nav} />
		<div class="query-meta">
			<QueryTerms {q} {nav} />
			<ViewControls {view} {layout} {loading} {found} {nav} />
		</div>
		<QueryFields onpick={(name) => bar.start(name)} />
	</section>

	{#if error}
		<div class="error" role="alert">
			{error.message}
			{#if suggested}
				· <a href={searchURL(suggested, view)}>Did you mean <span class="mono">{error.body.suggest}</span>?</a>
			{/if}
		</div>
	{/if}

	<div class="body">
		<Facets {q} {facets} {programs} {nav} />

		<section aria-label="Results" class="results" class:dim={loading}>
			{#if !loading && !error && rows.length === 0}
				<p class="empty">Nothing matches. Remove a term, or check the hosts view.</p>
			{/if}
			<Results {rows} {layout} />
			{#if next && !loading}<More onmore={loadMore} />{/if}
		</section>
	</div>
</div>

<style>
	.query-area {
		display: flex;
		flex-direction: column;
		gap: 12px;
	}
	.query-meta {
		display: flex;
		gap: 12px;
		flex-wrap: wrap;
		align-items: center;
		justify-content: space-between;
	}
	.body {
		display: flex;
		gap: 32px;
		flex-wrap: wrap;
		align-items: flex-start;
	}
	.results {
		flex: 999 1 560px;
		min-width: 0;
		display: flex;
		flex-direction: column;
		gap: 4px;
	}
	.results.dim {
		opacity: 0.6;
	}
	/* A wide screen keeps the query and the facets in view: facets and
	   results each scroll on their own. */
	@media (min-width: 721px) {
		.search {
			height: 100%;
			padding-bottom: 0;
		}
		.query-area,
		.search > .error {
			flex: none;
		}
		.body {
			flex: 1 1 auto;
			min-height: 0;
			flex-wrap: nowrap;
			align-items: stretch;
		}
		.results {
			min-height: 0;
			overflow-y: auto;
			overscroll-behavior: contain;
			padding-bottom: 32px;
		}
	}
</style>
