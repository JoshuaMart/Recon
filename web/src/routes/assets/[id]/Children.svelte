<script lang="ts">
	import { displayKey } from '#lib/format.ts';
	import type { Child } from '#lib/types.ts';
	import Lifecycle from '#lib/components/Lifecycle.svelte';
	import Status from '#lib/components/Status.svelte';

	let { assets }: { assets: Child[] } = $props();
</script>

<section class="panel" aria-label="Under this asset">
	<h2>Under this asset</h2>
	<ul>
		{#each assets as c (c.asset_id)}
			<li>
				<span class="status"><Status code={c.page_status} /></span>
				<a class="mono" href="/assets/{c.asset_id}">{displayKey(c.kind, c.key)}</a>
				<span class="title">{c.page_title ?? ''}</span>
				{#if c.lifecycle !== 'active'}<Lifecycle state={c.lifecycle} />{/if}
			</li>
		{/each}
	</ul>
</section>

<style>
	ul {
		list-style: none;
		margin: 0;
		padding: 0;
		display: grid;
		grid-template-columns: 44px minmax(0, 1fr) minmax(0, 1fr) auto;
		gap: 0 12px;
		font-size: 13px;
	}
	/* The columns of the list, so that titles line up. */
	li {
		display: grid;
		grid-column: 1 / -1;
		grid-template-columns: subgrid;
		row-gap: 4px;
		align-items: center;
		min-height: 34px;
		border-top: 1px solid var(--line-soft);
	}
	li:first-child {
		border-top: 0;
	}
	a {
		width: fit-content;
		color: var(--text-strong);
		text-decoration: none;
		overflow-wrap: anywhere;
	}
	.title {
		color: var(--muted);
		overflow-wrap: anywhere;
	}
	@media (hover: hover) {
		a:hover {
			color: var(--accent-text);
		}
	}
	@media (max-width: 720px) {
		ul {
			grid-template-columns: 44px minmax(0, 1fr) auto;
		}
		li {
			padding: 8px 0;
		}
		.title {
			grid-row: 2;
			grid-column: 2 / -1;
		}
		.title:empty {
			display: none;
		}
	}
</style>
