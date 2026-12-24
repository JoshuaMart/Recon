<script lang="ts">
	import { lineageText } from '#lib/change.ts';
	import type { Asset } from '#lib/types.ts';

	let { asset }: { asset: Asset['asset'] } = $props();
</script>

<section class="panel" aria-label="Why it is here">
	<h2>Why it is here</h2>
	<p class="small">{#if asset.discovery_source === 'mentioned'}Named by another asset{:else}Found by <strong>{asset.discovery_source}</strong>{/if}{#if asset.parent_id}, under <a href="/assets/{asset.parent_id}">its parent</a>{/if}.</p>
	{#if asset.lineage?.length}
		<ol class="lineage">
			{#each asset.lineage as step, i (i)}
				<li>
					{lineageText(step)}
					{#if step.run}<a class="small" href="/runs/{step.run}">run</a>{/if}
				</li>
			{/each}
		</ol>
	{/if}
</section>

<style>
	.lineage {
		margin: 0;
		padding: 0 0 0 18px;
		display: flex;
		flex-direction: column;
		gap: 4px;
		font-size: 13px;
	}
</style>
