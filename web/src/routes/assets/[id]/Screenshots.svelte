<script lang="ts">
	import { ago, dateTime } from '#lib/format.ts';
	import type { Screenshot } from '#lib/types.ts';

	let { shots, key }: { shots: Screenshot[]; key: string } = $props();

	let shown = $state(0);
	const shot = $derived(shots[shown]);
</script>

<section class="panel" aria-label="Screenshot">
	<h2>Screenshot</h2>
	{#if shot}
		<a href={shot.url} target="_blank" rel="noreferrer">
			<img class="shot big" src={shot.url} alt="Screenshot of {key}, {dateTime(shot.taken_at)}" width={shot.width} height={shot.height} />
		</a>
		<div class="under">
		<p class="muted small">Taken {ago(shot.taken_at)}</p>
		{#if shots.length > 1}
			<div class="earlier" role="group" aria-label="Distinct screenshots">
				{#each shots as s, i (s.id)}
					<button type="button" class="thumb" aria-pressed={i === shown} aria-label="Screenshot from {dateTime(s.taken_at)}" onclick={() => (shown = i)}>
						<img class="shot" src={s.thumbnail_url} alt="" width="80" height="50" />
					</button>
				{/each}
			</div>
		{/if}
		</div>
	{/if}
</section>

<style>
	.big {
		width: 100%;
		height: auto;
		max-height: 420px;
	}
	.under {
		display: flex;
		flex-wrap: wrap;
		justify-content: space-between;
		gap: 8px 16px;
	}
	.earlier {
		display: flex;
		gap: 8px;
		flex-wrap: wrap;
	}
	.thumb {
		padding: 0;
		border: 0;
		background: transparent;
		border-radius: 8px;
		cursor: pointer;
		opacity: 0.6;
	}
	.thumb[aria-pressed='true'] {
		opacity: 1;
		outline: 2px solid var(--accent);
		outline-offset: 2px;
	}
</style>
