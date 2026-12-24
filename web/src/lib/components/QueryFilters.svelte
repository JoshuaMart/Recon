<script lang="ts">
	import type { Filter, Option } from '#lib/filters.ts';
	import { choose, clear, others, picked, without } from '#lib/query.ts';
	import FilterMenu from './FilterMenu.svelte';

	// What a query holds, each piece once: in the filter of its field, or as a
	// term beside them.
	let { q, menus, nav }: {
		q: string;
		menus: { filter: Filter; options: Option[] }[];
		nav: (to: { q: string }) => void;
	} = $props();

	const rest = $derived(others(q, menus.map((m) => m.filter.field)));
</script>

<div class="filters" role="group" aria-label="Filters">
	{#each menus as { filter, options } (filter.field)}
		<FilterMenu
			{filter}
			{options}
			picked={picked(q, filter.field)}
			onchoose={(value, to) => nav({ q: choose(q, filter.field, value, to) })}
			onclear={() => nav({ q: clear(q, filter.field) })}
		/>
	{/each}
	{#each rest as t (t.index + t.text)}
		<span class="term">
			<span class="text" title={t.text}>{t.text}</span>
			<button type="button" aria-label="Remove {t.text}" onclick={() => nav({ q: without(q, t.index) })}>
				<svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.5" stroke-linecap="round" aria-hidden="true"><path d="M6 6l12 12M18 6 6 18" /></svg>
			</button>
		</span>
	{/each}
	{#if q}<button class="all" type="button" onclick={() => nav({ q: '' })}>Clear all</button>{/if}
</div>

<style>
	.filters {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: 8px;
	}
	.term {
		flex: none;
		display: inline-flex;
		align-items: center;
		max-width: min(420px, 100%);
		height: 32px;
		padding-left: 10px;
		border-radius: 8px;
		background: var(--accent-soft);
		box-shadow: inset 0 0 0 1px oklch(0.72 0.15 162 / 0.35);
		font-family: var(--mono);
		font-size: 12px;
		color: var(--text-strong);
	}
	.text {
		overflow: hidden;
		text-overflow: ellipsis;
		white-space: nowrap;
	}
	.term button {
		flex: none;
		display: grid;
		place-items: center;
		width: 28px;
		height: 100%;
		padding: 0;
		border: 0;
		border-radius: 8px;
		background: none;
		color: var(--accent-text);
		cursor: pointer;
	}
	.all {
		flex: none;
		height: 32px;
		padding: 0 8px;
		border: 0;
		border-radius: 8px;
		background: none;
		color: var(--muted);
		font: inherit;
		font-size: 13px;
		cursor: pointer;
	}
	@media (hover: hover) {
		.term button:hover, .all:hover { color: var(--text-strong); }
	}
	/* One line to swipe: wrapped, the filters would push the results off the screen. */
	@media (max-width: 720px) {
		.filters {
			flex-wrap: nowrap;
			overflow-x: auto;
			margin: 0 -16px;
			padding: 2px 16px;
			scrollbar-width: none;
		}
		.term, .all { height: 40px; }
		.term { max-width: 260px; }
		.term button { width: 36px; }
	}
</style>
