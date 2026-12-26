<script lang="ts">
	import type { Asset } from '#lib/types.ts';

	let { cur }: { cur: Asset['current'] } = $props();

	const values = $derived((cur.headers ?? {}) as Record<string, string>);
	const names = $derived(Object.keys(values).sort());
	// The names cover every hop, the values the page the browser ended on.
	const before = $derived(((cur.header_names ?? []) as string[]).filter((n) => !(n in values)));
</script>

<section class="panel" aria-label="Response headers">
	<details>
		<summary><h2>Response headers</h2> <span class="num muted">{names.length + before.length}</span></summary>
		{#if names.length}
			<dl class="kv">
				{#each names as n (n)}
					<dt class="mono">{n}</dt>
					<dd class="mono">{#if values[n]}{values[n]}{:else}<span class="none">changes on every request, not kept</span>{/if}</dd>
				{/each}
			</dl>
		{/if}
		{#if before.length}
			<p class="muted small">Only on a redirect before it: <span class="mono">{before.join(', ')}</span></p>
		{/if}
	</details>
</section>

<style>
	summary {
		cursor: pointer;
		font-size: 12px;
	}
	h2 {
		display: inline;
		margin: 0 4px;
		font-size: 11px;
		font-weight: 600;
		letter-spacing: 0.05em;
		text-transform: uppercase;
		color: var(--faint);
	}
	.kv {
		grid-template-columns: fit-content(240px) minmax(0, 1fr);
		margin-top: 12px;
		font-size: 12px;
	}
	.kv dt {
		overflow-wrap: anywhere;
	}
	.none {
		font-family: var(--sans);
		color: var(--faint);
	}
	.small {
		margin-top: 12px;
	}
	@media (max-width: 720px) {
		.kv {
			grid-template-columns: minmax(0, 1fr);
			gap: 0;
		}
		.kv dd {
			margin-bottom: 8px;
		}
	}
</style>
