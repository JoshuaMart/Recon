<script lang="ts">
	import { ago, count } from '#lib/format.ts';
	import type { Wildcard } from '#lib/types.ts';

	let { wildcards, onscan }: { wildcards: Wildcard[]; onscan: (w: Wildcard) => void } = $props();
</script>

<section class="panel" aria-label="Wildcards">
	<h2>Wildcards</h2>
	{#if wildcards.length}
		<ul class="wildcards">
			{#each wildcards as w (w.id)}
				<li class:inactive={!w.active}>
					<div>
						<span class="mono">*.{w.apex}</span>
						<span class="muted small num">
							{w.last_recon_at ? 'recon ' + ago(w.last_recon_at) : 'never scanned'}{#if w.assets_found} · {count(w.assets_found)} assets{/if}
						</span>
					</div>
					{#if w.active}<button class="btn btn-sm" type="button" aria-label="Scan {w.apex}" onclick={() => onscan(w)}>Scan</button>{/if}
				</li>
			{/each}
		</ul>
	{:else}
		<p class="muted small">None. An apex rule makes one.</p>
	{/if}
</section>

<style>
	.wildcards {
		list-style: none;
		margin: 0;
		padding: 0;
		display: flex;
		flex-direction: column;
		gap: 8px;
		font-size: 13px;
	}
	.wildcards li {
		display: flex;
		justify-content: space-between;
		gap: 8px;
		align-items: center;
	}
	.wildcards li div {
		display: flex;
		flex-direction: column;
		min-width: 0;
	}
	.wildcards .inactive {
		opacity: 0.55;
	}
</style>
