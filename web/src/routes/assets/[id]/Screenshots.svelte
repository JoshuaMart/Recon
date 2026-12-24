<script lang="ts">
	import { ago, dateTime } from '#lib/format.ts';
	import type { Screenshot } from '#lib/types.ts';

	let { shots, key, canRender }: { shots: Screenshot[]; key: string; canRender: boolean } = $props();

	let shown = $state(0);
	const shot = $derived(shots[shown]);
</script>

<section class="panel" aria-label="Screenshot">
	<h2>Screenshot</h2>
	{#if shot}
		<a href={shot.url} target="_blank" rel="noreferrer">
			<img class="shot big" src={shot.url} alt="Screenshot of {key}, {dateTime(shot.taken_at)}" width={shot.width} height={shot.height} />
		</a>
		<p class="muted small">Taken {ago(shot.taken_at)} · {shot.width}×{shot.height}</p>
		{#if shots.length > 1}
			<div class="earlier" role="group" aria-label="Distinct screenshots">
				{#each shots as s, i (s.id)}
					<button type="button" class="thumb" aria-pressed={i === shown} aria-label="Screenshot from {dateTime(s.taken_at)}" onclick={() => (shown = i)}>
						<img class="shot" src={s.thumbnail_url} alt="" width="120" height="75" />
					</button>
				{/each}
			</div>
		{/if}
	{:else}
		<p class="muted">No screenshot yet.{canRender ? ' Render now takes one.' : ''}</p>
	{/if}
</section>

<style>
	.big {
		width: 100%;
		height: auto;
		max-height: 640px;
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
