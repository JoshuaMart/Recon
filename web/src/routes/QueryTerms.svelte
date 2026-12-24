<script lang="ts">
	import { terms, without } from '#lib/query.ts';

	let { q, nav }: { q: string; nav: (to: { q: string }) => void } = $props();

	const chips = $derived(terms(q));
</script>

{#if chips.length}
	<ul aria-label="Terms" class="terms">
		{#each chips as t, i (t + i)}
			<li>
				<span>{t}</span>
				<button type="button" class="chip-x" aria-label="Remove {t}" onclick={() => nav({ q: without(q, i) })}>
					<svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.5" stroke-linecap="round" aria-hidden="true"
						><path d="M6 6l12 12M18 6 6 18" /></svg
					>
				</button>
			</li>
		{/each}
	</ul>
{:else}
	<p class="muted hint">Every service, newest first. Press <kbd>/</kbd> to search.</p>
{/if}

<style>
	.terms {
		list-style: none;
		margin: 0;
		padding: 0;
		display: flex;
		gap: 6px;
		flex-wrap: wrap;
	}
	.terms li {
		display: inline-flex;
		align-items: center;
		gap: 4px;
		height: 26px;
		padding: 0 4px 0 10px;
		border-radius: 999px;
		background: oklch(0.22 0.007 260);
		box-shadow: var(--ring);
		font-family: var(--mono);
		font-size: 12px;
		color: oklch(0.88 0.008 260);
	}
	.chip-x {
		width: 20px;
		height: 20px;
		border-radius: 999px;
		border: 0;
		background: transparent;
		color: var(--faint);
		display: grid;
		place-items: center;
		cursor: pointer;
		padding: 0;
	}
	.hint {
		margin: 0;
		font-size: 13px;
	}
	kbd {
		font-family: var(--mono);
		font-size: 11px;
		color: var(--faint);
		border: 1px solid oklch(0.34 0.008 260);
		border-radius: 4px;
		padding: 1px 5px;
	}
	@media (hover: hover) {
		.chip-x:hover {
			color: var(--text-strong);
			background: var(--pressed);
		}
	}
</style>
