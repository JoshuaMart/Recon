<script lang="ts">
	import { onMount } from 'svelte';
	import { api } from '#lib/api.ts';

	interface Field {
		name: string;
		doc: string;
	}

	let { onpick }: { onpick: (name: string) => void } = $props();
	let fields = $state<Field[]>([]);

	onMount(async () => {
		fields = (await api.get<{ fields: Field[] }>('/api/search/fields')).fields;
	});
</script>

{#if fields.length}
	<details class="fields">
		<summary>Fields</summary>
		<div class="field-grid">
			{#each fields as f (f.name)}
				<button type="button" class="field" onclick={() => onpick(f.name)}>
					<span class="mono">{f.name}</span>
					<span class="muted">{f.doc}</span>
				</button>
			{/each}
		</div>
	</details>
{/if}

<style>
	.fields summary {
		font-size: 12px;
		color: var(--faint);
		cursor: pointer;
		width: max-content;
	}
	.field-grid {
		margin-top: 8px;
		display: grid;
		grid-template-columns: repeat(auto-fill, minmax(260px, 1fr));
		gap: 2px 12px;
	}
	.field {
		font: inherit;
		font-size: 12px;
		text-align: start;
		display: flex;
		gap: 8px;
		padding: 4px 6px;
		border: 0;
		border-radius: 6px;
		background: transparent;
		color: var(--text-body);
		cursor: pointer;
		min-width: 0;
	}
	.field .muted {
		overflow: hidden;
		text-overflow: ellipsis;
		white-space: nowrap;
	}
	@media (hover: hover) {
		.field:hover {
			background: var(--control);
		}
	}
</style>
