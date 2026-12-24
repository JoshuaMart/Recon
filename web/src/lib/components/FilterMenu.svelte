<script lang="ts">
	import Popover from './Popover.svelte';
	import type { Filter, Option } from '#lib/filters.ts';
	import { count } from '#lib/format.ts';
	import { type Picked, same } from '#lib/query.ts';

	let { filter, options, picked, onchoose, onclear }: {
		filter: Filter;
		options: Option[];
		picked: Picked;
		onchoose: (value: string, to: 'include' | 'exclude' | 'none') => void;
		onclear: () => void;
	} = $props();

	let text = $state('');

	const has = (list: string[], v: string) => list.some((x) => same(x, v));
	const active = $derived(picked.include.length + picked.exclude.length > 0);
	/** What is picked and the server does not count comes first: it must be possible to take it off. */
	const all = $derived([
		...[...picked.include, ...picked.exclude].filter((v) => !options.some((o) => same(o.value, v))).map((value): Option => ({ value })),
		...options
	]);
	const read = (o: Option) => (o.value === '*' ? 'any' : (o.label ?? o.value));
	const typed = $derived(text.trim());
	const listed = $derived(all.filter((o) => read(o).toLowerCase().includes(typed.toLowerCase())));
	const unlisted = $derived(filter.free && typed !== '' && !all.some((o) => same(o.value, typed)));

	const short = (list: string[]) => list.slice(0, 2).map((v) => read(all.find((o) => same(o.value, v)) ?? { value: v })).join(', ') + (list.length > 2 ? ` +${list.length - 2}` : '');
	const summary = $derived(
		[picked.include.length && short(picked.include), picked.exclude.length && 'not ' + short(picked.exclude)].filter(Boolean).join(', ')
	);

	function add(value: string) {
		onchoose(value, 'include');
		text = '';
	}

	function onkeydown(e: KeyboardEvent) {
		if (e.key !== 'Enter' || !typed) return;
		e.preventDefault();
		if (listed.length) add(listed[0].value);
		else if (unlisted) add(typed);
	}
</script>

<div class="filter" class:active>
	<Popover label="{filter.title} filter" class="filter-trigger">
		{#snippet trigger()}
			<span>{filter.title}{#if active}<span class="sum">{summary}</span>{/if}</span>
			{#if !active}
				<svg width="12" height="12" viewBox="0 0 16 16" fill="none" aria-hidden="true"><path d="M4 6l4 4 4-4" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" /></svg>
			{/if}
		{/snippet}
		{#snippet children()}
			{#if filter.free}
				<input class="input find" type="text" aria-label="Find a value" placeholder="Find or type a value" autocomplete="off" spellcheck="false" bind:value={text} {onkeydown} />
			{/if}
			<ul>
				{#each listed as o (o.value)}
					{@const kept = has(picked.include, o.value)}
					{@const out = has(picked.exclude, o.value)}
					<li class:out>
						<button class="value" type="button" aria-pressed={kept} onclick={() => onchoose(o.value, kept ? 'none' : 'include')}>
							<span class="box" aria-hidden="true">
								{#if kept}<svg width="12" height="12" viewBox="0 0 16 16" fill="none"><path d="M3 8.5l3.2 3L13 5" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round" /></svg>{/if}
							</span>
							<span class="name">{read(o)}</span>
							{#if o.count !== undefined}<span class="num n">{count(o.count)}</span>{/if}
						</button>
						<button class="not" type="button" aria-pressed={out} aria-label="Exclude {read(o)}" onclick={() => onchoose(o.value, out ? 'none' : 'exclude')}>
							{out ? 'Excluded' : 'Exclude'}
						</button>
					</li>
				{/each}
			</ul>
			{#if unlisted}
				<button class="value typed" type="button" onclick={() => add(typed)}>Filter on <span class="mono">{typed}</span></button>
			{:else if !listed.length}
				<p class="muted small none">No value in these results.</p>
			{/if}
		{/snippet}
	</Popover>
	{#if active}
		<button class="clear" type="button" aria-label="Clear {filter.title}" onclick={onclear}>
			<svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.5" stroke-linecap="round" aria-hidden="true"><path d="M6 6l12 12M18 6 6 18" /></svg>
		</button>
	{/if}
</div>

<style>
	.filter {
		flex: none;
		display: inline-flex;
		max-width: 100%;
		border-radius: 8px;
		box-shadow: inset 0 0 0 1px var(--line-strong);
		color: var(--text-body);
	}
	.filter.active {
		background: var(--accent-soft);
		box-shadow: inset 0 0 0 1px oklch(0.72 0.15 162 / 0.35);
		color: var(--accent-text);
	}
	.filter :global(.filter-trigger) {
		font: inherit;
		font-size: 13px;
		font-weight: 500;
		display: inline-flex;
		align-items: center;
		gap: 6px;
		height: 32px;
		padding: 0 10px;
		border: 0;
		border-radius: inherit;
		background: none;
		color: inherit;
		cursor: pointer;
		white-space: nowrap;
	}
	.sum {
		margin-left: 6px;
		color: var(--text-strong);
	}
	.clear {
		display: grid;
		place-items: center;
		width: 28px;
		padding: 0;
		border: 0;
		border-radius: inherit;
		background: none;
		color: inherit;
		cursor: pointer;
	}
	.find {
		width: 100%;
		margin-bottom: 6px;
	}
	ul {
		list-style: none;
		margin: 0;
		padding: 0;
	}
	li {
		display: flex;
		align-items: center;
		border-radius: 8px;
	}
	.value {
		flex: 1 1 auto;
		min-width: 0;
		display: flex;
		align-items: center;
		gap: 10px;
		min-height: 34px;
		padding: 0 8px;
		border: 0;
		border-radius: 8px;
		background: none;
		color: var(--text-body);
		font: inherit;
		font-size: 13px;
		text-align: start;
		cursor: pointer;
	}
	.typed {
		width: 100%;
		gap: 6px;
		color: var(--accent-text);
	}
	.box {
		flex: none;
		display: grid;
		place-items: center;
		width: 16px;
		height: 16px;
		border-radius: 4px;
		box-shadow: inset 0 0 0 1px var(--faint);
	}
	.value[aria-pressed='true'] { color: var(--text-strong); }
	.value[aria-pressed='true'] .box {
		background: var(--accent);
		box-shadow: none;
		color: var(--bg);
	}
	.name {
		overflow: hidden;
		text-overflow: ellipsis;
		white-space: nowrap;
	}
	.out .name {
		text-decoration: line-through;
		color: var(--faint);
	}
	.n {
		margin-left: auto;
		font-size: 12px;
		color: var(--faint);
	}
	.not {
		flex: none;
		min-height: 34px;
		width: 68px;
		padding: 0 8px;
		border: 0;
		border-radius: 8px;
		background: none;
		color: var(--faint);
		font: inherit;
		font-size: 12px;
		text-align: end;
		cursor: pointer;
	}
	.not[aria-pressed='true'] { color: var(--bad); }
	.none { padding: 8px; }
	@media (hover: hover) {
		li:hover, .typed:hover { background: var(--control-hover); }
		.not:hover, .clear:hover { color: var(--text-strong); }
		/* Out of the way until it is aimed at, by the mouse or the keyboard. */
		.not[aria-pressed='false'] { opacity: 0; }
		li:hover .not, .not:focus-visible { opacity: 1; }
	}
	@media (max-width: 720px) {
		.filter :global(.filter-trigger) { height: 40px; padding: 0 12px; }
		.clear { width: 36px; }
		.value, .not { min-height: 44px; font-size: 14px; }
		.find { height: 44px; font-size: 16px; }
	}
</style>
