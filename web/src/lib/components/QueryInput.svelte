<script lang="ts">
	import { onMount } from 'svelte';
	import { api } from '#lib/api.ts';
	import Popover from './Popover.svelte';

	interface Field {
		name: string;
		doc: string;
		example: string;
	}

	let { q, context = '', label, placeholder = 'tech:nginx@<1.25 status:2xx -cdn:*', extra = [], onsearch }: {
		q: string;
		/** What else the search depends on. */
		context?: string;
		label: string;
		placeholder?: string;
		/** The fields this screen takes on top of the language's. */
		extra?: Field[];
		onsearch: (q: string) => void;
	} = $props();

	let draft = $state('');
	let fields = $state<Field[]>([]);
	let input: HTMLInputElement;

	$effect(() => {
		// A search that changed, even by its context only, replaces what was being typed.
		void context;
		draft = q;
	});

	onMount(() => {
		api.get<{ fields: Field[] }>('/api/search/fields').then((r) => (fields = r.fields));
	});

	/** Starts a term on a field, for its value to be typed. */
	function start(field: string) {
		draft = (draft ? draft + ' ' : '') + field + ':';
		input.focus();
	}

	function onkeydown(e: KeyboardEvent) {
		const t = e.target as HTMLElement;
		if (e.key === '/' && !['INPUT', 'TEXTAREA', 'SELECT'].includes(t.tagName)) {
			e.preventDefault();
			input.focus();
			input.select();
		}
	}

	function submit(e: SubmitEvent) {
		e.preventDefault();
		onsearch(draft.trim());
	}
</script>

<svelte:window {onkeydown} />

<div class="query">
	<form onsubmit={submit} role="search">
		<label for="q" class="sr-only">{label}</label>
		<svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true"
			><circle cx="11" cy="11" r="7" /><path d="m20 20-3.5-3.5" stroke-linecap="round" /></svg
		>
		<input
			id="q"
			bind:this={input}
			bind:value={draft}
			spellcheck="false"
			autocomplete="off"
			autocapitalize="off"
			enterkeyhint="search"
			{placeholder}
		/>
	</form>
	{#if draft.trim() !== q}
		<span class="hint small"><kbd>Enter</kbd> to search</span>
	{:else if !draft}
		<kbd class="slash" aria-hidden="true">/</kbd>
	{/if}
	<Popover label="Fields" width={960} class="btn btn-sm">
		{#snippet trigger()}Fields{/snippet}
		{#snippet children(close)}
			<ul class="fields">
				{#each [...extra, ...fields] as f (f.name)}
					<li>
						<button type="button" class="field" title={f.example} onclick={() => { close(); start(f.name); }}>
							<span class="mono">{f.name}</span>
							<span class="muted small">{f.doc}</span>
						</button>
					</li>
				{/each}
			</ul>
		{/snippet}
	</Popover>
</div>

<style>
	.query {
		flex: 1 1 auto;
		min-width: 0;
		display: flex;
		align-items: center;
		gap: 10px;
		height: 44px;
		padding: 0 8px 0 12px;
		border-radius: 10px;
		background: var(--raised);
		border: 1px solid oklch(0.34 0.008 260);
		color: var(--faint);
	}
	.query:has(input:focus) {
		border-color: var(--accent);
	}
	.query form {
		flex: 1 1 auto;
		min-width: 0;
		height: 100%;
		display: flex;
		align-items: center;
		gap: 10px;
	}
	.query svg {
		flex: none;
	}
	.query input {
		flex: 1 1 auto;
		min-width: 0;
		height: 100%;
		border: 0;
		outline: 0;
		background: transparent;
		color: var(--text-strong);
		font-family: var(--mono);
		font-size: 14px;
	}
	.query input::placeholder {
		color: var(--faint);
	}
	.hint {
		flex: none;
	}
	kbd {
		font-family: var(--mono);
		font-size: 11px;
		color: var(--faint);
		border: 1px solid oklch(0.34 0.008 260);
		border-radius: 4px;
		padding: 1px 5px;
	}
	/* All of them at once where there is room, read down each column. */
	.fields {
		list-style: none;
		margin: 0;
		padding: 0;
		columns: 3 270px;
		column-gap: 8px;
	}
	.fields li {
		break-inside: avoid;
	}
	.field {
		width: 100%;
		min-height: 34px;
		padding: 5px 10px;
		border: 0;
		border-radius: 8px;
		background: none;
		color: var(--text);
		font: inherit;
		font-size: 13px;
		text-align: start;
		cursor: pointer;
		display: grid;
		align-items: center;
		grid-template-columns: 96px minmax(0, 1fr);
		gap: 10px;
	}
	@media (hover: hover) {
		.field:hover {
			background: var(--control-hover);
		}
	}
	@media (max-width: 720px) {
		.query input {
			font-size: 16px;
		}
		.hint,
		.slash {
			display: none;
		}
		.field {
			min-height: 44px;
		}
	}
</style>
