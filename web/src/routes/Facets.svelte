<script lang="ts">
	import { count, label } from '#lib/format.ts';
	import { isTerm, quote, terms, toggle } from '#lib/query.ts';
	import type { FacetValue, Program } from '#lib/types.ts';
	import Combobox from '#lib/components/Combobox.svelte';

	let {
		q,
		facets,
		programs,
		nav
	}: {
		q: string;
		facets: Record<string, FacetValue[]>;
		programs: Program[];
		nav: (to: { q: string }) => void;
	} = $props();

	const facetOrder: [string, string][] = [
		['technologies', 'Technologies'],
		['status', 'Status'],
		['ports', 'Ports'],
		['programs', 'Programs'],
		['triage', 'Triage'],
		['state', 'Lifecycle'],
		['cdn', 'CDN']
	];

	// Values shown before a facet is opened.
	const shown = 5;
	let expanded = $state<Record<string, boolean>>({});

	const chips = $derived(terms(q));
	const active = $derived(new Set(chips));
	const programTerm = (name: string) => 'program:' + quote(name);
	const pickedPrograms = $derived(chips.filter((t) => t.startsWith('program:') && isTerm(t)));
	// Every program, not only the 20 the facet counts: the count is shown
	// when this query has one.
	const programOptions = $derived.by(() => {
		const counts = new Map((facets.programs ?? []).map((f) => [f.value, f.count]));
		return programs
			.filter((p) => p.state !== 'archived' || counts.has(p.name))
			.map((p) => ({ value: p.name, label: p.name, hint: counts.has(p.name) ? count(counts.get(p.name)!) : undefined }))
			.sort((a, b) => (counts.get(b.value) ?? -1) - (counts.get(a.value) ?? -1) || a.label.localeCompare(b.label));
	});
</script>

<aside aria-label="Facets" class="facets">
	{#each facetOrder as [k, title] (k)}
		{#if k === 'programs'}
			{#if programs.length}
				<section>
					<h2 class="label">{title}</h2>
					<Combobox
						id="facet-program"
						label="Filter by program"
						placeholder="Filter by program"
						options={programOptions}
						full
						onpick={(o) => {
							const t = programTerm(o.value);
							if (!active.has(t)) nav({ q: toggle(q, t) });
						}}
					/>
					{#each pickedPrograms as t (t)}
						<button class="facet" type="button" aria-pressed="true" onclick={() => nav({ q: toggle(q, t) })} aria-label="Remove {t}">
							<span class="v">{t.slice('program:'.length).replace(/^"|"$/g, '')}</span>
							<span class="c" aria-hidden="true">×</span>
						</button>
					{/each}
				</section>
			{/if}
		{:else if facets[k]?.length}
			{@const all = facets[k]}
			{@const open = expanded[k]}
			<section>
				<h2 class="label">{title}</h2>
				{#each all as v, i (v.term)}
					{#if open || i < shown || active.has(v.term)}
						<button class="facet" type="button" aria-pressed={active.has(v.term)} onclick={() => nav({ q: toggle(q, v.term) })}>
							<span class="v">{label(v.value)}</span>
							<span class="num c">{count(v.count)}</span>
						</button>
					{/if}
				{/each}
				{#if all.length > shown}
					<button class="facet-more" type="button" aria-expanded={!!open} onclick={() => (expanded[k] = !open)}>
						{open ? 'Show less' : `Show ${all.length - shown} more`}
					</button>
				{/if}
			</section>
		{/if}
	{/each}
</aside>

<style>
	.facets {
		flex: 1 1 220px;
		max-width: 260px;
		display: flex;
		flex-direction: column;
		gap: 24px;
	}
	.facets section {
		display: flex;
		flex-direction: column;
		gap: 2px;
	}
	.facets h2 {
		margin: 0 0 4px 8px;
	}
	.facet {
		font: inherit;
		font-size: 13px;
		display: flex;
		justify-content: space-between;
		gap: 12px;
		height: 30px;
		padding: 0 8px;
		border-radius: 6px;
		border: 0;
		background: transparent;
		color: var(--text-body);
		cursor: pointer;
		text-align: start;
		align-items: center;
	}
	.facet-more {
		font: inherit;
		font-size: 12px;
		text-align: start;
		height: 26px;
		padding: 0 8px;
		border: 0;
		border-radius: 6px;
		background: transparent;
		color: var(--accent-text);
		cursor: pointer;
		width: max-content;
	}
	.facets :global(.combo) {
		margin-bottom: 4px;
	}
	.facet[aria-pressed='true'] {
		background: oklch(0.26 0.04 162);
		color: var(--text-strong);
	}
	.facet .v {
		overflow: hidden;
		text-overflow: ellipsis;
		white-space: nowrap;
	}
	.facet .c {
		font-size: 12px;
		color: var(--faint);
	}
	@media (hover: hover) {
		.facet:hover {
			background: var(--control);
		}
	}
	@media (min-width: 721px) {
		.facets {
			flex: 0 0 240px;
			min-height: 0;
			overflow-y: auto;
			overscroll-behavior: contain;
			padding-bottom: 32px;
			scrollbar-width: thin;
		}
	}
	@media (max-width: 720px) {
		.facets {
			max-width: none;
			order: 2;
		}
	}
</style>
