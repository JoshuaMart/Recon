<script lang="ts">
	import { onMount } from 'svelte';
	import { api, message } from '#lib/api.ts';
	import { ago, count, dateTime, duration, label, runKind } from '#lib/format.ts';
	import { qs } from '#lib/links.ts';
	import { param, setParams } from '#lib/params.ts';
	import type { Program, Run } from '#lib/types.ts';

	let runs = $state<Run[]>([]);
	let loaded = $state(false);
	let error = $state('');
	let programs = $state(new Map<string, string>());

	const kinds = [
		['all', 'All', ''],
		['recon', 'Recon', 'A wildcard enumerated from its sources'],
		['verification', 'Verification', 'Known hosts probed again'],
		['candidate', 'CT candidates', 'Names from certificates, probed once']
	];
	const states: [string, string, (r: Run) => boolean][] = [
		['', 'Any state', () => true],
		['flight', 'In flight', (r) => r.state === 'queued' || r.state === 'running'],
		['failed', 'Failed or degraded', (r) => r.state === 'failed' || r.state === 'timed_out' || !!r.ingest?.degraded]
	];
	const kind = $derived(param('kind', kinds.map(([k]) => k)));
	const outcome = $derived(param('state', states.map(([k]) => k)));

	async function load() {
		try {
			runs = (await api.get<{ runs: Run[] }>('/api/runs')).runs;
			loaded = true;
			error = '';
		} catch (e) {
			error = message(e);
		}
	}

	onMount(() => {
		load();
		// Without the names, the runs still read.
		api.get<{ programs: Program[] }>('/api/programs').then((r) => (programs = new Map(r.programs.map((p) => [p.id, p.name]))), () => {});
		const t = setInterval(() => {
			if (runs.some((r) => r.state === 'queued' || r.state === 'running')) load();
		}, 10_000);
		return () => clearInterval(t);
	});

	const inState = $derived(runs.filter(states.find(([k]) => k === outcome)![2]));
	const of = (k: string) => (k === 'all' ? inState : inState.filter((r) => r.kind === k));
	const rows = $derived(of(kind));
	const tone: Record<string, string> = { succeeded: 'ok', running: 'info', queued: 'info', failed: 'bad', timed_out: 'bad' };
	const brought = (r: Run, q = '') => '/changes' + qs({ q, view: 'all', run: r.id });
	const n = (r: Run, k: string) => (r.ingest?.[k] as number | undefined) ?? 0;
</script>

<svelte:head><title>Runs · Recon</title></svelte:head>

{#snippet number(v: number | null, href = '')}
	{#if v === null}<span class="zero">—</span>{:else if v && href}<a class="plain" {href}>{count(v)}</a>{:else}<span class:zero={!v}>{count(v)}</span>{/if}
{/snippet}

<div class="page wide fill">
	<div class="page-head">
		<div>
			<h1>Runs</h1>
			<p>The last 100 FastRecon runs, newest first.</p>
		</div>
	</div>

	<div class="toolbar">
		<div role="group" aria-label="Kind" class="seg-group">
			{#each kinds as [k, name, what] (k)}
				<button class="seg" type="button" title={what} aria-pressed={kind === k} onclick={() => setParams({ kind: k === 'all' ? '' : k })}>
					{name} <span class="num">{of(k).length}</span>
				</button>
			{/each}
		</div>
		<label class="sr-only" for="state">State</label>
		<select id="state" class="select" value={outcome} onchange={(e) => setParams({ state: e.currentTarget.value })}>
			{#each states as [k, name] (k)}<option value={k}>{name}</option>{/each}
		</select>
	</div>

	{#if error}<p class="error" role="alert">{error}</p>{/if}

	<div class="table-wrap">
		<table class="stack">
			<thead>
				<tr>
					<th scope="col">Run</th>
					<th scope="col">Program</th>
					<th scope="col">State</th>
					<th scope="col">Trigger</th>
					<th scope="col">Queued</th>
					<th scope="col" class="end">Took</th>
					<th scope="col" class="end">Hosts</th>
					<th scope="col" class="end">New assets</th>
					<th scope="col" class="end">Changes</th>
				</tr>
			</thead>
			<tbody>
				{#each rows as r (r.id)}
					<tr>
						<td class="run">
							<a class="name" href="/runs/{r.id}">{runKind(r.kind)} {#if r.apex}<span class="mono">*.{r.apex}</span>{:else}<span class="muted">{r.stage}</span>{/if}</a>
							{#if r.error}<div class="err small" title={r.error}>{r.error}</div>{/if}
						</td>
						<td>{#if programs.has(r.program_id)}<a class="plain" href="/programs/{r.program_id}">{programs.get(r.program_id)}</a>{/if}</td>
						<td><span class="badge {tone[r.state] ?? ''}">{label(r.state)}</span>{#if r.ingest?.degraded}<span class="badge warn">degraded</span>{/if}</td>
						<td class="muted">{r.trigger}</td>
						<td class="muted num" title={dateTime(r.queued_at)}>{ago(r.queued_at)}</td>
						<td class="num end" class:blank={!r.started_at} data-label="Took">{duration(r.started_at, r.finished_at)}</td>
						<td class="num end" class:blank={!r.ingest} data-label="Hosts">{@render number(r.ingest ? n(r, 'hosts') : null)}</td>
						<td class="num end" class:blank={!r.ingest} data-label="New assets">{@render number(r.ingest ? n(r, 'assets_created') + n(r, 'services_created') : null, brought(r, 'change:new_asset'))}</td>
						<td class="num end" class:blank={!r.ingest} data-label="Changes">{@render number(r.ingest ? n(r, 'changes') : null, brought(r))}</td>
					</tr>
				{:else}
					<tr>
						<td colspan="9" class="empty">
							{#if !loaded}{error ? '' : 'Loading…'}{:else if runs.length}No run matches.{:else}No run yet. Scan one of the <a href="/wildcards">wildcards</a> to start one.{/if}
						</td>
					</tr>
				{/each}
			</tbody>
		</table>
	</div>
</div>

<style>
	.run {
		max-width: 520px;
	}
	.err {
		color: oklch(0.8 0.1 25);
		overflow: hidden;
		text-overflow: ellipsis;
		white-space: nowrap;
	}
	td .badge + .badge {
		margin-left: 6px;
	}
	@media (max-width: 720px) {
		.err {
			flex-basis: 100%;
			white-space: normal;
		}
	}
</style>
