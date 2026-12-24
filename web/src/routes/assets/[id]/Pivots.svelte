<script lang="ts">
	import { plural } from '#lib/format.ts';
	import { searchURL } from '#lib/links.ts';
	import type { Pivot } from '#lib/types.ts';

	let { pivots }: { pivots: Pivot[] } = $props();
</script>

<section class="panel" aria-label="Pivots">
	<h2>Pivots</h2>
	<ul class="pivots">
		{#each pivots as p (p.kind + p.value)}
			<li class:generic={p.generic}>
				<a href={searchURL(p.query)}>
					<span class="muted kind">{p.kind}</span>
					<span class="mono val">{p.value}</span>
				</a>
				<span class="num muted">
					{#if p.others === 0}only here{:else}{p.others} {plural(p.others, 'other')}, {p.programs} {plural(p.programs, 'program')}{/if}
				</span>
			</li>
		{/each}
	</ul>
</section>

<style>
	.pivots {
		list-style: none;
		margin: 0;
		padding: 0;
		display: flex;
		flex-direction: column;
		gap: 8px;
	}
	.pivots li {
		display: flex;
		flex-direction: column;
		gap: 2px;
		font-size: 13px;
		min-width: 0;
	}
	.pivots a {
		display: flex;
		gap: 8px;
		text-decoration: none;
		min-width: 0;
	}
	.pivots .kind {
		flex: none;
		width: 52px;
	}
	.pivots .val {
		overflow: hidden;
		text-overflow: ellipsis;
		white-space: nowrap;
	}
	.pivots .num {
		font-size: 12px;
		padding-left: 60px;
	}
	.pivots .generic {
		opacity: 0.62;
	}
</style>
