<script lang="ts">
	import { searchURL } from '#lib/links.ts';
	import { quote } from '#lib/query.ts';
	import type { Asset } from '#lib/types.ts';
	import LongList from './LongList.svelte';

	let { cur }: { cur: Asset['current'] } = $props();
</script>

<section class="panel" aria-label="In the page">
	<h2>In the page</h2>
	<LongList title="Talks to" items={cur.external_hosts ?? []} />
	<LongList title="WebSockets" items={cur.web_sockets ?? []} />
	<LongList title="Cookies" items={cur.cookie_names ?? []}>
		{#snippet item(name)}<a href={searchURL('cookie:' + quote(name))}>{name}</a>{/snippet}
	</LongList>
</section>

<style>
	.panel {
		gap: 16px;
	}
	a {
		color: inherit;
		text-decoration: none;
	}
	@media (hover: hover) {
		a:hover {
			color: var(--accent-text);
		}
	}
</style>
