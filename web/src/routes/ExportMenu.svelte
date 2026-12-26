<script lang="ts">
	import { api } from '#lib/api.ts';
	import { exportURL } from '#lib/links.ts';

	let { q, view, close }: { q: string; view: string; close: () => void } = $props();

	let twins = $state(true);
	let count = $state<{ urls: number; all: number }>();

	const omit = $derived(twins ? 'twins' : '');

	// What is left out is counted, so nothing goes missing in silence. Without the
	// count the export still works.
	$effect(() => {
		const url = exportURL({ q, view, omit }, '/count');
		let current = true;
		count = undefined;
		api.get<{ urls: number; all: number }>(url).then(
			(c) => { if (current) count = c; },
			() => {}
		);
		return () => { current = false; };
	});

	const complete = [
		['hosts', 'hosts.txt', 'Hosts'],
		['csv', 'results.csv', 'CSV'],
		['json', 'results.ndjson', 'JSON lines']
	];
	const n = (v: number) => v.toLocaleString('en');
</script>

<a class="item" href={exportURL({ q, view, format: 'urls', omit })} download="urls.txt" onclick={close}>
	URLs
	<span class="muted small" aria-live="polite">
		{#if count}{count.urls === count.all ? n(count.all) : `${n(count.urls)} of ${n(count.all)}`}{/if}
	</span>
</a>
<label><input type="checkbox" bind:checked={twins} /> Skip HTTP when HTTPS says the same</label>
<ul>
	{#each complete as [format, file, name] (format)}
		<li><a class="item" href={exportURL({ q, view, format })} download={file} onclick={close}>{name}</a></li>
	{/each}
</ul>

<style>
	ul {
		list-style: none;
		margin: 0;
		padding: 6px 0 0;
		border-top: 1px solid var(--line);
	}
	.item {
		display: flex;
		align-items: center;
		justify-content: space-between;
		gap: 12px;
		min-height: 34px;
		padding: 5px 10px;
		border-radius: 8px;
		color: var(--text);
		font-size: 13px;
		text-decoration: none;
	}
	label {
		display: flex;
		align-items: center;
		gap: 8px;
		min-height: 30px;
		margin-bottom: 6px;
		padding: 0 10px;
		font-size: 12px;
		color: var(--muted);
		cursor: pointer;
	}
	input {
		margin: 0;
	}
	@media (hover: hover) {
		.item:hover {
			background: var(--control-hover);
		}
	}
	@media (max-width: 720px) {
		.item,
		label {
			min-height: 44px;
		}
	}
</style>
