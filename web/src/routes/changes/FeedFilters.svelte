<script lang="ts">
	import { changeKinds } from '#lib/change.ts';
	import { label } from '#lib/format.ts';
	import { isTerm, quote, terms, toggle, without } from '#lib/query.ts';
	import type { Program } from '#lib/types.ts';
	import Combobox from '#lib/components/Combobox.svelte';

	let { q, view, run, programs, nav }: { q: string; view: string; run: string; programs: Program[]; nav: (to: { q: string }) => void } = $props();

	let draft = $state('');

	$effect(() => {
		// A feed that changed, even by its view or run only, replaces what was being typed.
		void view;
		void run;
		draft = q;
	});

	const chips = $derived(terms(q));
	const kindTerm = $derived(chips.find((t) => t.startsWith('change:') && isTerm(t)) ?? '');
	const kind = $derived(kindTerm.slice('change:'.length));
	const programOptions = $derived(
		programs
			.filter((p) => p.state !== 'archived')
			.map((p) => ({ value: p.name, label: p.name, hint: p.origin === 'manual' ? 'manual' : (p.platform ?? '') }))
			.sort((a, b) => a.label.localeCompare(b.label))
	);

	function submit(e: SubmitEvent) {
		e.preventDefault();
		nav({ q: draft.trim() });
	}

	function setKind(k: string) {
		const rest = kindTerm ? toggle(q, kindTerm) : q;
		nav({ q: k ? toggle(rest, 'change:' + k) : rest });
	}
</script>

<div class="filters">
	<form class="query" role="search" onsubmit={submit}>
		<label for="q" class="sr-only">Filter changes</label>
		<input id="q" class="mono" bind:value={draft} spellcheck="false" autocomplete="off" placeholder="tech:wordpress change:tech_version_changed" />
	</form>
	<label class="sr-only" for="kind">Kind of change</label>
	<select id="kind" class="select" value={kind} onchange={(e) => setKind(e.currentTarget.value)}>
		<option value="">Any change</option>
		{#each changeKinds as k (k)}<option value={k}>{label(k)}</option>{/each}
		{#if kind && !changeKinds.includes(kind)}
			<option value={kind}>{label(kind)}</option>
		{/if}
	</select>
	<Combobox
		id="program"
		label="Filter by program"
		placeholder="Filter by program"
		options={programOptions}
		onpick={(o) => {
			const t = 'program:' + quote(o.value);
			if (!chips.includes(t)) nav({ q: toggle(q, t) });
		}}
	/>
</div>

{#if chips.length}
	<ul aria-label="Terms" class="terms">
		{#each chips as t, i (t + i)}
			<li>
				<span>{t}</span>
				<button type="button" class="chip-x" aria-label="Remove {t}" onclick={() => nav({ q: without(q, i) })}>×</button>
			</li>
		{/each}
	</ul>
{/if}

<style>
	.filters {
		display: flex;
		gap: 10px;
		align-items: center;
		flex-wrap: wrap;
	}
	.query {
		flex: 999 1 360px;
		min-width: 0;
		display: flex;
		height: 34px;
		border-radius: 8px;
		background: var(--raised);
		border: 1px solid var(--line-strong);
	}
	.query:focus-within {
		border-color: var(--accent);
	}
	.query input {
		flex: 1;
		min-width: 0;
		border: 0;
		outline: 0;
		background: transparent;
		color: var(--text-strong);
		font-size: 13px;
		padding: 0 10px;
	}
	.terms {
		list-style: none;
		margin: 0;
		padding: 0;
		display: flex;
		gap: 6px;
		flex-wrap: wrap;
	}
	.terms li {
		display: inline-flex;
		align-items: center;
		gap: 4px;
		height: 24px;
		padding: 0 4px 0 10px;
		border-radius: 999px;
		background: oklch(0.22 0.007 260);
		box-shadow: var(--ring);
		font-family: var(--mono);
		font-size: 12px;
	}
	.chip-x {
		border: 0;
		background: transparent;
		color: var(--faint);
		cursor: pointer;
		font-size: 14px;
		padding: 0 4px;
	}
</style>
