<script lang="ts">
	import { diff } from '#lib/change.ts';
	import { ago, dateTime, label } from '#lib/format.ts';
	import type { AssetChange } from '#lib/types.ts';

	let { changes }: { changes: AssetChange[] } = $props();
</script>

<section class="panel" aria-label="Timeline">
	<h2>Timeline</h2>
	{#if changes.length}
		<ol class="timeline">
			{#each changes as c, i (i)}
				<li>
					<time class="num muted" datetime={c.at} title={dateTime(c.at)}>{ago(c.at)}</time>
					<div>
						<strong>{label(c.kind)}{c.layer ? ` · ${c.layer}` : ''}</strong>
						<p class="mono small diff">{diff(c)}</p>
					</div>
				</li>
			{/each}
		</ol>
	{:else}
		<p class="muted">No change recorded.</p>
	{/if}
</section>

<style>
	.timeline {
		list-style: none;
		margin: 0;
		padding: 0;
		display: flex;
		flex-direction: column;
		gap: 8px;
	}
	.timeline li {
		display: grid;
		grid-template-columns: 110px 1fr;
		gap: 12px;
		font-size: 13px;
	}
	.timeline time {
		font-size: 12px;
	}
	.diff {
		color: var(--muted);
		overflow-wrap: anywhere;
	}
</style>
