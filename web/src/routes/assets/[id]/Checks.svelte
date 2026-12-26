<script lang="ts">
	import { ago, due } from '#lib/format.ts';
	import type { Asset, Layer } from '#lib/types.ts';

	let { cur, layers, web }: { cur: Asset['current']; layers: Layer[]; web: boolean } = $props();

	// The layer the browser measures: a render, as this screen names it.
	const browser = 'fingerprint';

	// The current state dates the probes of a host only: each layer has its own.
	const probed = $derived(layers.filter((l) => l.layer !== browser).map((l) => l.last_checked_at).sort().at(-1));
	const failing = $derived(layers.filter((l) => l.informative_failures + l.non_informative_failures > 0));
	const failures = (l: Layer) =>
		[l.informative_failures && `${l.informative_failures} counted`, l.non_informative_failures && `${l.non_informative_failures} inconclusive`].filter(Boolean).join(', ');
</script>

<section class="panel" aria-label="Checks">
	<h2>Checks</h2>
	<dl class="kv">
		<dt>Last probe</dt><dd>{ago(probed)}</dd>
		{#if cur.kind === 'fqdn'}<dt>Next probe</dt><dd>{due(cur.next_full_at)}</dd>{/if}
		{#if web}
			<dt>Last render</dt><dd>{ago(cur.last_render_at)}</dd>
			<dt>Next render</dt><dd>{due(cur.next_render_at)}</dd>
		{/if}
	</dl>
	{#if failing.length}
		<h3 class="label">Failures in a row</h3>
		<dl class="kv">
			{#each failing as l (l.layer)}
				<dt>{l.layer === browser ? 'render' : l.layer}</dt>
				<dd>{failures(l)}<br /><span class="muted">last ok {ago(l.last_ok_at)}</span></dd>
			{/each}
		</dl>
	{/if}
</section>
