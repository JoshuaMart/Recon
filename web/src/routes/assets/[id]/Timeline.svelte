<script lang="ts">
	import { isCut, kindTone, parts } from '#lib/change.ts';
	import { ago, dateTime, label } from '#lib/format.ts';
	import type { AssetChange } from '#lib/types.ts';
	import Moved from '#lib/components/Moved.svelte';

	let { changes }: { changes: AssetChange[] } = $props();

	const most = 20;
	let all = $state(false);
	const shown = $derived(all ? changes : changes.slice(0, most));

	// The changes shown whole.
	let whole = $state<AssetChange[]>([]);
	const toggle = (c: AssetChange) => (whole = whole.includes(c) ? whole.filter((x) => x !== c) : [...whole, c]);
</script>

<section class="panel" aria-label="Timeline">
	<h2>Timeline</h2>
	{#if changes.length}
		<ol>
			{#each shown as c, i (i)}
				{@const full = whole.includes(c)}
				<li>
					<!-- What one run or render brought is dated once. -->
					<time class="num" class:sr-only={shown[i - 1]?.at === c.at} datetime={c.at} title={dateTime(c.at)}>{ago(c.at)}</time>
					<span class="kind"><span class="badge {kindTone[c.kind] ?? ''}">{label(c.kind)}</span></span>
					<div class="what">
						<Moved change={c} {full} />
						{#if isCut(parts(c))}
							<button class="btn btn-sm" type="button" aria-expanded={full} onclick={() => toggle(c)}>{full ? 'Show less' : 'Show everything'}</button>
						{/if}
					</div>
				</li>
			{/each}
		</ol>
		{#if !all && changes.length > most}
			<button class="btn btn-sm older" type="button" onclick={() => (all = true)}>Show the {changes.length - most} older</button>
		{/if}
	{:else}
		<p class="muted small">No change recorded.</p>
	{/if}
</section>

<style>
	ol {
		list-style: none;
		margin: 0;
		padding: 0;
	}
	li {
		display: grid;
		grid-template-columns: 100px 150px minmax(0, 1fr);
		gap: 4px 12px;
		align-items: start;
		padding: 8px 0;
		border-top: 1px solid var(--line-soft);
	}
	li:first-child {
		border-top: 0;
		padding-top: 0;
	}
	time {
		grid-column: 1;
		padding-top: 1px;
		font-size: 12px;
		color: var(--faint);
	}
	.kind {
		grid-column: 2;
	}
	.what {
		grid-column: 3;
		display: flex;
		flex-direction: column;
		align-items: flex-start;
		gap: 8px;
		min-width: 0;
	}
	.what > :global(*) {
		max-width: 100%;
	}
	.older {
		align-self: center;
	}
	@media (max-width: 720px) {
		li {
			grid-template-columns: auto minmax(0, 1fr);
		}
		.kind {
			grid-column: 1;
			grid-row: 1;
		}
		time {
			grid-column: 2;
			grid-row: 1;
			text-align: end;
		}
		.what {
			grid-column: 1 / -1;
		}
	}
</style>
