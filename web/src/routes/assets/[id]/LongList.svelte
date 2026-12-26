<script lang="ts">
	import type { Snippet } from 'svelte';

	// One value a line, the first ones until the rest is asked for.
	let { title, items, most = 6, item }: { title: string; items: string[]; most?: number; item?: Snippet<[string]> } = $props();

	let all = $state(false);
	// One more line costs no more than the button that hides it.
	const shown = $derived(all || items.length <= most + 1 ? items : items.slice(0, most));
</script>

{#if items.length}
	<div class="block">
		<h3>{title} <span class="num">{items.length}</span></h3>
		<ul>
			{#each shown as v (v)}<li class="mono">{#if item}{@render item(v)}{:else}{v}{/if}</li>{/each}
		</ul>
		{#if items.length > most + 1}
			<button class="btn btn-sm" type="button" aria-expanded={all} onclick={() => (all = !all)}>{all ? 'Show fewer' : `Show all ${items.length}`}</button>
		{/if}
	</div>
{/if}

<style>
	.block {
		display: flex;
		flex-direction: column;
		align-items: flex-start;
		gap: 6px;
		min-width: 0;
	}
	h3 {
		font-size: 13px;
		font-weight: 500;
		color: var(--text-body);
	}
	h3 .num {
		margin-left: 4px;
		font-weight: 400;
		color: var(--faint);
	}
	ul {
		list-style: none;
		margin: 0;
		padding: 0;
		width: 100%;
		font-size: 12px;
		line-height: 1.7;
		color: var(--muted);
	}
	li {
		overflow-wrap: anywhere;
	}
</style>
