<script lang="ts">
	import type { Child } from '#lib/types.ts';
	import Status from '#lib/components/Status.svelte';

	let { assets }: { assets: Child[] } = $props();
</script>

<section class="panel" aria-label="Under this asset">
	<h2>Under this asset</h2>
	<ul class="children">
		{#each assets as c (c.asset_id)}
			<li>
				<a class="mono" href="/assets/{c.asset_id}">{c.key}</a>
				<Status code={c.page_status} />
				<span class="muted">{c.page_title ?? ''}</span>
			</li>
		{/each}
	</ul>
</section>

<style>
	.children {
		list-style: none;
		margin: 0;
		padding: 0;
		display: flex;
		flex-direction: column;
		gap: 8px;
	}
	.children li {
		display: flex;
		gap: 10px;
		align-items: center;
		flex-wrap: wrap;
		font-size: 13px;
	}
</style>
