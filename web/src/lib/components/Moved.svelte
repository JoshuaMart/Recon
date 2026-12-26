<script lang="ts">
	import { isLong, mostParts, mostValues, parts, type Part } from '#lib/change.ts';
	import type { Change } from '#lib/types.ts';

	let { change, full = false }: {
		change: Pick<Change, 'kind' | 'before' | 'after'>;
		/** Every value, whole, rather than the first ones on a line. */
		full?: boolean;
	} = $props();

	const ps = $derived(parts(change));
	const list = (v: string | undefined) => (v === undefined ? [] : [v]);
</script>

{#snippet values(list: string[] | undefined, sign: string, word: string)}
	{#if list?.length}
		<span class={word} title={list.join('\n')}><span class="sr-only">{word}</span><span aria-hidden="true">{sign}</span>{list.slice(0, mostValues).join(', ')}{list.length > mostValues ? ` and ${list.length - mostValues} more` : ''}</span>
	{/if}
{/snippet}

{#snippet scalar(p: Part)}
	{#if p.from !== undefined}<span class="from" class:removed={p.to === undefined} title={p.from}>{p.from}</span>{/if}
	{#if p.from !== undefined && p.to !== undefined}<span class="arrow" aria-label="to">→</span>{/if}
	{#if p.to !== undefined}<span class="to" title={p.to}>{p.to}</span>{/if}
{/snippet}

{#if full}
	<dl class="full">
		{#each ps as p, i (i)}
			<dt class="name">{p.name}</dt>
			<dd>
				{#if isLong(p) || p.gone || p.came}
					{#each [...list(p.from), ...(p.gone ?? [])] as v, j (j)}<span class="line removed"><span class="sr-only">removed</span><span aria-hidden="true">−</span><span>{v}</span></span>{/each}
					{#each [...list(p.to), ...(p.came ?? [])] as v, j (j)}<span class="line added"><span class="sr-only">added</span><span aria-hidden="true">+</span><span>{v}</span></span>{/each}
				{:else}
					{@render scalar(p)}
				{/if}
			</dd>
		{/each}
	</dl>
{:else}
	<span class="parts">
		{#each ps.slice(0, mostParts) as p, i (i)}
			<span class="part">
				{#if p.name}<span class="name">{p.name}</span>{/if}
				{@render values(p.gone, '−', 'removed')}
				{@render values(p.came, '+', 'added')}
				{@render scalar(p)}
			</span>
		{/each}
		{#if ps.length > mostParts}<span class="faint">and {ps.length - mostParts} more</span>{/if}
	</span>
{/if}

<style>
	.parts {
		display: flex;
		flex-wrap: wrap;
		gap: 2px 18px;
		min-width: 0;
		padding-top: 1px;
		font-size: 12px;
	}
	.part {
		display: inline-flex;
		flex-wrap: wrap;
		gap: 0 7px;
		max-width: 100%;
		min-width: 0;
		font-family: var(--mono);
		color: var(--text-body);
	}
	.part > :not(.sr-only) {
		max-width: 100%;
		overflow: hidden;
		text-overflow: ellipsis;
		white-space: nowrap;
	}
	.full {
		display: grid;
		grid-template-columns: fit-content(180px) minmax(0, 1fr);
		gap: 6px 14px;
		margin: 0;
		padding-top: 1px;
		font-size: 12px;
	}
	.full dd {
		margin: 0;
		min-width: 0;
		font-family: var(--mono);
		color: var(--text-body);
		overflow-wrap: anywhere;
	}
	.line {
		display: grid;
		grid-template-columns: 1ch minmax(0, 1fr);
		gap: 7px;
	}
	.name {
		font-family: var(--sans);
		color: var(--faint);
		overflow-wrap: anywhere;
	}
	.faint {
		color: var(--faint);
	}
	.from,
	.arrow {
		color: var(--muted);
	}
	.added {
		color: var(--ok-text);
	}
	.removed {
		color: var(--bad);
	}
</style>
