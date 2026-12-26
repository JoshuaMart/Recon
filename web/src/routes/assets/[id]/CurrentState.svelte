<script lang="ts">
	import type { Asset } from '#lib/types.ts';
	import Status from '#lib/components/Status.svelte';

	let { cur, web }: { cur: Asset['current']; web: boolean } = $props();

	// A site that opens for one and refuses the other says something in itself.
	const disagree = $derived(cur.browser_status != null && cur.status_code != null && cur.browser_status !== cur.status_code);
	const files = $derived([cur.has_robots && 'robots.txt', cur.has_sitemap && 'sitemap.xml', cur.has_llms_txt && 'llms.txt'].filter(Boolean));
	const shield = $derived<[string, string][]>(
		cur.cdn && cur.cdn === cur.waf ? [['CDN and WAF', cur.cdn]] : [['CDN', cur.cdn], ['WAF', cur.waf]]
	);
</script>

{#snippet lines(values: string[])}
	{#each values as v (v)}<span class="mono line">{v}</span>{/each}
{/snippet}

<section class="panel" aria-label="Current state">
	<h2>Current state</h2>
	<div class="groups">
		{#if web}
			<div>
				<h3>Answer</h3>
				<dl class="kv">
					{#if disagree}
						<dt>To the browser</dt>
						<dd class="both"><Status code={cur.browser_status} />{#if cur.browser_title}<span>{cur.browser_title}</span>{/if}</dd>
						<dt>To the probe</dt>
						<dd class="both"><Status code={cur.status_code} />{#if cur.title}<span>{cur.title}</span>{/if}</dd>
					{:else if cur.page_status != null}
						<dt>Status</dt>
						<dd class="both"><Status code={cur.page_status} />{#if cur.page_title}<span>{cur.page_title}</span>{/if}</dd>
					{:else}
						<dt>Status</dt><dd class="muted">no answer yet</dd>
					{/if}
					{#if cur.final_url}<dt>Redirects to</dt><dd class="mono">{cur.final_url}</dd>{/if}
					{#if cur.redirect_hosts?.length > 1}<dt>Through</dt><dd>{@render lines(cur.redirect_hosts)}</dd>{/if}
					{#if cur.server}<dt>Server</dt><dd class="mono">{cur.server}</dd>{/if}
					{#if files.length}<dt>Files</dt><dd class="mono">{files.join(', ')}</dd>{/if}
				</dl>
			</div>
		{/if}
		<div>
			<h3>Network</h3>
			<dl class="kv">
				<dt>Addresses</dt><dd>{#if cur.ips?.length}{@render lines(cur.ips)}{:else}<span class="muted">none known</span>{/if}</dd>
				{#if cur.cname?.length}<dt>CNAME</dt><dd>{@render lines(cur.cname)}</dd>{/if}
				{#each shield as [name, value] (name)}{#if value}<dt>{name}</dt><dd>{value}</dd>{/if}{/each}
				{#if cur.asn}<dt>Owner</dt><dd>{cur.asn_org ?? ''} <span class="muted">AS{cur.asn}</span></dd>{/if}
				{#if cur.country}<dt>Country</dt><dd>{cur.country}</dd>{/if}
			</dl>
		</div>
	</div>
</section>

<style>
	/* Side by side when nothing is beside the panel, one under the other otherwise. */
	.groups {
		display: grid;
		grid-template-columns: repeat(auto-fit, minmax(min(100%, 340px), 1fr));
		gap: 20px 32px;
	}
	h3 {
		margin-bottom: 8px;
		font-size: 13px;
		font-weight: 500;
		color: var(--text-body);
	}
	.line {
		display: block;
	}
	.both {
		display: flex;
		align-items: baseline;
		gap: 8px;
	}
	.both > span {
		min-width: 0;
	}
</style>
