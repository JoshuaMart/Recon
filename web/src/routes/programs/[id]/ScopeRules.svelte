<script lang="ts">
	import { api, message } from '#lib/api.ts';
	import { ago, dateTime, label } from '#lib/format.ts';
	import type { Rule } from '#lib/types.ts';

	let {
		programID,
		rules,
		synced,
		onclose,
		onadded
	}: {
		programID: string;
		rules: Rule[];
		/** Whether ScopesExtractor gives this program its rules. */
		synced: boolean;
		onclose: (r: Rule) => void;
		onadded: () => Promise<void>;
	} = $props();

	let showClosed = $state(false);
	let draft = $state({ kind: 'include', matcher: 'apex', pattern: '', note: '' });
	let error = $state('');

	const shown = $derived(rules.filter((r) => showClosed || r.in_force));
	const closed = $derived(rules.filter((r) => !r.in_force).length);

	async function add(e: SubmitEvent) {
		e.preventDefault();
		error = '';
		try {
			await api.post(`/api/programs/${programID}/rules`, { ...draft, note: draft.note || undefined });
			draft.pattern = '';
			draft.note = '';
			await onadded();
		} catch (err) {
			error = message(err);
		}
	}
</script>

<section class="panel" aria-label="Scope rules">
	<div class="head">
		<h2>Scope rules</h2>
		{#if closed}
			<label class="toggle"><input type="checkbox" bind:checked={showClosed} /> Show {closed} closed</label>
		{/if}
	</div>
	<div class="table-wrap flat">
		<table>
			<thead>
				<tr><th scope="col">Rule</th><th scope="col">Pattern</th><th scope="col">Origin</th><th scope="col">Since</th><th scope="col"><span class="sr-only">Action</span></th></tr>
			</thead>
			<tbody>
				{#each shown as r (r.id)}
					<tr class:closed={!r.in_force}>
						<td><span class="badge {r.kind === 'include' ? 'ok' : 'bad'}">{r.kind}</span> <span class="muted">{label(r.matcher)}</span></td>
						<td class="mono">{r.pattern}{#if r.note}<div class="muted small">{r.note}</div>{/if}</td>
						<td class="muted">{r.origin}</td>
						<td class="muted num" title={dateTime(r.valid_from)}>{r.in_force ? ago(r.valid_from) : 'closed ' + ago(r.valid_to)}</td>
						<td class="end">{#if r.in_force && r.origin === 'local'}<button class="btn btn-sm" type="button" onclick={() => onclose(r)}>Close</button>{/if}</td>
					</tr>
				{:else}
					<tr><td colspan="5" class="empty">No rule: nothing is in scope yet.</td></tr>
				{/each}
			</tbody>
		</table>
	</div>
	<form class="rule-form" onsubmit={add}>
		<label class="sr-only" for="rk">Kind</label>
		<select id="rk" class="select" bind:value={draft.kind}><option value="include">Include</option><option value="exclude">Exclude</option></select>
		<label class="sr-only" for="rm">Matcher</label>
		<select id="rm" class="select" bind:value={draft.matcher}>
			<option value="apex">apex</option>
			<option value="fqdn">fqdn</option>
			<option value="url_prefix">URL prefix</option>
			<option value="cidr">CIDR</option>
		</select>
		<label class="sr-only" for="rp">Pattern</label>
		<input id="rp" class="input mono grow" placeholder="example.com" bind:value={draft.pattern} required />
		<label class="sr-only" for="rn">Note</label>
		<input id="rn" class="input" placeholder="Note (optional)" bind:value={draft.note} />
		<button class="btn btn-primary" type="submit" disabled={!draft.pattern.trim()}>Add rule</button>
	</form>
	{#if error}<p class="error">{error}</p>{/if}
	{#if synced}<p class="muted small">Synced rules follow ScopesExtractor. A local exclusion narrows them.</p>{/if}
</section>

<style>
	.head {
		display: flex;
		justify-content: space-between;
		align-items: center;
	}
	.head h2 {
		font-size: 11px;
		font-weight: 600;
		letter-spacing: 0.05em;
		text-transform: uppercase;
		color: var(--faint);
	}
	.toggle {
		font-size: 12px;
		color: var(--muted);
		display: flex;
		gap: 6px;
		align-items: center;
	}
	.flat {
		box-shadow: none;
		background: transparent;
	}
	tr.closed td {
		opacity: 0.55;
	}
	.grow {
		flex: 1 1 200px;
	}
	.rule-form {
		display: flex;
		gap: 8px;
		flex-wrap: wrap;
		align-items: flex-start;
	}
</style>
