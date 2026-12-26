<script lang="ts">
	import { count, plural } from '#lib/format.ts';
	import { searchURL } from '#lib/links.ts';
	import type { Pivot } from '#lib/types.ts';

	let { pivots }: { pivots: Pivot[] } = $props();

	const linking = $derived(pivots.filter((p) => !p.generic));
	const generic = $derived(pivots.filter((p) => p.generic));
</script>

{#snippet rows(list: Pivot[])}
	<ul>
		{#each list as p (p.kind + p.value)}
			<li>
				<a href={searchURL(p.query)} title={p.value}>
					<span class="kind">{p.kind}</span>
					<span class="mono val">{p.value}</span>
				</a>
				<span class="num shared">
					{#if p.others === 0}only here{:else}{count(p.others)} {plural(p.others, 'other')}{#if p.programs > 1}, {p.programs} programs{/if}{/if}
				</span>
			</li>
		{/each}
	</ul>
{/snippet}

<section class="panel" aria-label="Pivots">
	<h2>Pivots</h2>
	{#if linking.length}
		{@render rows(linking)}
	{:else}
		<p class="muted small">Nothing here links it to a few other assets.</p>
	{/if}
	{#if generic.length}
		<details>
			<summary>{generic.length} that {generic.length === 1 ? 'links' : 'link'} nothing: everywhere, or only here</summary>
			{@render rows(generic)}
		</details>
	{/if}
</section>

<style>
	ul {
		list-style: none;
		margin: 0;
		padding: 0;
		display: flex;
		flex-direction: column;
		gap: 6px;
		font-size: 12px;
	}
	li {
		display: flex;
		justify-content: space-between;
		gap: 12px;
		min-width: 0;
	}
	a {
		display: flex;
		gap: 8px;
		min-width: 0;
		text-decoration: none;
	}
	.kind {
		flex: none;
		width: 48px;
		color: var(--muted);
	}
	.val {
		overflow: hidden;
		text-overflow: ellipsis;
		white-space: nowrap;
	}
	.shared {
		flex: none;
		color: var(--muted);
	}
	summary {
		cursor: pointer;
		font-size: 12px;
		color: var(--muted);
	}
	details ul {
		margin-top: 10px;
	}
	details .val {
		color: var(--text-body);
	}
</style>
