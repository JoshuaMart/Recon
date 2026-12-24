<script lang="ts">
	let { name, label, sort, onsort, end = false, down = false }: {
		name: string;
		label: string;
		/** The column sorted on, with a minus when the last comes first. */
		sort: string;
		onsort: (sort: string) => void;
		end?: boolean;
		/** Whether the first click puts the highest first. */
		down?: boolean;
	} = $props();

	const up = $derived(sort === name);
	const isDown = $derived(sort === '-' + name);
	const next = $derived(up ? '-' + name : isDown ? name : down ? '-' + name : name);
</script>

<th scope="col" class:end aria-sort={up ? 'ascending' : isDown ? 'descending' : undefined}>
	<button type="button" class:on={up || isDown} onclick={() => onsort(next)}>
		{label}
		<svg width="10" height="10" viewBox="0 0 16 16" fill="none" aria-hidden="true">
			<path d={up ? 'M3 10l5-5 5 5' : 'M3 6l5 5 5-5'} stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round" />
		</svg>
	</button>
</th>

<style>
	button {
		display: inline-flex;
		align-items: center;
		gap: 5px;
		padding: 0;
		border: 0;
		background: none;
		color: inherit;
		font: inherit;
		letter-spacing: inherit;
		text-transform: inherit;
		cursor: pointer;
	}
	.on { color: var(--text-strong); }
	svg { opacity: 0; }
	.on svg { opacity: 1; }
	@media (hover: hover) {
		button:hover { color: var(--text-strong); }
		button:not(.on):hover svg { opacity: .5; }
	}
</style>
