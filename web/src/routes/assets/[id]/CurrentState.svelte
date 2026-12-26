<script lang="ts">
	import { show } from '#lib/change.ts';
	import { ago, due } from '#lib/format.ts';
	import type { Asset, Layer } from '#lib/types.ts';
	import Status from '#lib/components/Status.svelte';

	let { cur, layers }: { cur: Asset['current']; layers: Layer[] } = $props();

	const failing = $derived(layers.some((l) => l.informative_failures + l.non_informative_failures > 0));
	// A site that opens for one and refuses the other says something in itself.
	const disagree = $derived(cur.browser_status != null && cur.status_code != null && cur.browser_status !== cur.status_code);
</script>

<section class="panel" aria-label="Current state">
	<h2>Current state</h2>
	<dl class="kv">
		{#if cur.page_status != null}
			<dt>Status</dt>
			<dd class="both"><Status code={cur.page_status} />{#if disagree}<span>in the browser</span>{/if}</dd>
		{/if}
		{#if cur.page_title}<dt>Title</dt><dd>{cur.page_title}</dd>{/if}
		{#if disagree}
			<dt>To the probe</dt>
			<dd class="both"><Status code={cur.status_code} />{#if cur.title}<span>{cur.title}</span>{/if}</dd>
		{/if}
		{#if cur.final_url}<dt>Redirects to</dt><dd class="mono">{cur.final_url}</dd>{/if}
		{#if cur.redirect_hosts?.length > 1}<dt>Through</dt><dd class="mono">{show(cur.redirect_hosts)}</dd>{/if}
		{#if cur.server}<dt>Server</dt><dd class="mono">{cur.server}</dd>{/if}
		<dt>Addresses</dt><dd class="mono">{show(cur.ips)}</dd>
		{#if cur.cname?.length}<dt>CNAME</dt><dd class="mono">{show(cur.cname)}</dd>{/if}
		{#if cur.cdn || cur.waf}<dt>CDN, WAF</dt><dd>{[cur.cdn, cur.waf].filter(Boolean).join(' · ')}</dd>{/if}
		{#if cur.asn}<dt>ASN</dt><dd>AS{cur.asn} {cur.asn_org ?? ''}</dd>{/if}
		{#if cur.country}<dt>Country</dt><dd>{cur.country}</dd>{/if}
		{#if cur.header_names?.length}<dt>Headers</dt><dd class="mono">{show(cur.header_names)}</dd>{/if}
		{#if cur.cookie_names?.length}<dt>Cookies</dt><dd class="mono">{show(cur.cookie_names)}</dd>{/if}
		{#if cur.external_hosts?.length}<dt>Talks to</dt><dd class="mono">{show(cur.external_hosts)}</dd>{/if}
		{#if cur.web_sockets?.length}<dt>WebSockets</dt><dd class="mono">{show(cur.web_sockets)}</dd>{/if}
		{#if cur.has_robots || cur.has_sitemap || cur.has_llms_txt}
			<dt>Files</dt><dd class="mono">{[cur.has_robots && 'robots.txt', cur.has_sitemap && 'sitemap.xml', cur.has_llms_txt && 'llms.txt'].filter(Boolean).join(', ')}</dd>
		{/if}
		<dt>Last render</dt><dd>{ago(cur.last_render_at)}</dd>
		<dt>Next render</dt><dd>{cur.next_render_at ? ago(cur.next_render_at) : '—'}</dd>
		{#if cur.kind === 'fqdn'}<dt>Next probe</dt><dd>{due(cur.next_full_at)}</dd>{/if}
	</dl>
	{#if failing}
		<h3 class="label">Failures</h3>
		<dl class="kv">
			{#each layers as l (l.layer)}
				<dt>{l.layer}</dt>
				<dd>{l.informative_failures} counted, {l.non_informative_failures} not, last ok {ago(l.last_ok_at)}</dd>
			{/each}
		</dl>
	{/if}
</section>

<style>
	.both {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: 4px 8px;
	}
</style>
