<script lang="ts">
	import { afterNavigate } from '$app/navigation';
	import { onMount } from 'svelte';
	import { api, message } from '#lib/api.ts';
	import { ago, count, dateTime, daysSince, label, plural } from '#lib/format.ts';
	import { searchURL } from '#lib/links.ts';
	import { param, setParams } from '#lib/params.ts';
	import { queueRecon, scan } from '#lib/recon.ts';
	import { sorted } from '#lib/sort.ts';
	import type { Run, Wildcard } from '#lib/types.ts';
	import Combobox from '#lib/components/Combobox.svelte';
	import Popover from '#lib/components/Popover.svelte';
	import SortHeader from '#lib/components/SortHeader.svelte';

	let wildcards = $state<Wildcard[]>([]);
	let runs = $state<Run[]>([]);
	let loaded = $state(false);
	let error = $state('');
	let notice = $state('');
	const filters = [
		['all', 'All'],
		['never', 'Never scanned'],
		['old', 'Older than 30 days'],
		['running', 'In flight']
	];
	const filter = $derived(param('show', filters.map(([k]) => k)));
	const program = $derived(param('program'));
	const platform = $derived(param('platform'));
	const sort = $derived(param('sort') || 'last');
	// Typed here first: read back from the address, a slow answer would undo a letter.
	let text = $state('');
	afterNavigate(({ type }) => {
		if (type !== 'goto') text = param('q');
	});

	let oldest = $state(10);
	let busy = $state(false);

	async function load() {
		try {
			const [w, r] = await Promise.all([
				api.get<{ wildcards: Wildcard[] }>('/api/wildcards?sort=oldest'),
				api.get<{ runs: Run[] }>('/api/runs')
			]);
			wildcards = w.wildcards;
			runs = r.runs;
			loaded = true;
			error = '';
		} catch (e) {
			error = String(e);
		}
	}

	onMount(() => {
		load();
		// While a recon is queued or running, its row follows it.
		const t = setInterval(() => {
			if (runs.some((r) => r.kind === 'recon' && (r.state === 'queued' || r.state === 'running'))) load();
		}, 10_000);
		return () => clearInterval(t);
	});

	const inFlight = $derived(
		new Map(runs.filter((r) => r.wildcard_id && (r.state === 'queued' || r.state === 'running')).map((r) => [r.wildcard_id!, r]))
	);
	const programs = $derived(
		[...new Map(wildcards.map((w) => [w.program_id, w.program_name])).entries()].sort((a, b) => a[1].localeCompare(b[1]))
	);
	const programOptions = $derived(
		programs.map(([id, name]) => {
			const n = wildcards.filter((w) => w.program_id === id).length;
			return { value: id, label: name, hint: `${n} ${plural(n, 'wildcard')}` };
		})
	);
	const platforms = $derived([...new Set(wildcards.map((w) => w.platform ?? 'manual'))].sort());
	const scoped = $derived(
		wildcards.filter(
			(w) =>
				(!program || w.program_id === program) &&
				(!platform || (w.platform ?? 'manual') === platform) &&
				w.apex.includes(text.trim().toLowerCase().replace(/^\*\./, ''))
		)
	);
	function shown(w: Wildcard, filter: string): boolean {
		const d = daysSince(w.last_recon_at);
		if (filter === 'never') return d === null;
		if (filter === 'old') return d !== null && d > 30;
		return filter !== 'running' || inFlight.has(w.id);
	}
	const columns = {
		apex: (w: Wildcard) => w.apex,
		program: (w: Wildcard) => w.program_name,
		// Never scanned is older than any date.
		last: (w: Wildcard) => (w.last_recon_at ? Date.parse(w.last_recon_at) : -Infinity),
		assets: (w: Wildcard) => w.assets_found,
		ct: (w: Wildcard) => w.ct?.names ?? 0
	};
	const kept = $derived(scoped.filter((w) => shown(w, filter)));
	const rows = $derived(sorted(kept, sort, columns));
	// Whatever the table is sorted on, the button takes the oldest.
	const waiting = $derived(sorted(kept, 'last', columns).filter((w) => !inFlight.has(w.id)));
	// What the button will queue: the oldest rows shown, not already in flight.
	const toScan = $derived(Math.min(Math.max(0, Math.floor(Number(oldest) || 0)), waiting.length));
	const onsort = (sort: string) => setParams({ sort: sort === 'last' ? '' : sort });

	async function scanOne(w: Wildcard) {
		notice = '';
		notice = await scan(w);
		await load();
	}

	// The oldest of what the table shows, whatever the filters: the button
	// never queues a wildcard filtered out.
	async function scanOldest(e: SubmitEvent, close: () => void) {
		e.preventDefault();
		busy = true;
		notice = '';
		try {
			const picked = waiting.slice(0, toScan);
			let n = 0;
			for (const w of picked) if ((await queueRecon(w)).queued) n++;
			notice = n ? `${n} ${plural(n, 'recon')} queued, oldest first.` : 'Nothing queued: every wildcard shown is already running or queued.';
			close();
			await load();
		} catch (err) {
			notice = String(err);
		} finally {
			busy = false;
		}
	}

	// The feed reads its apex set again every few minutes: the row says the
	// switch at once, the coverage follows on the next load.
	async function watch(w: Wildcard, box: HTMLInputElement) {
		const on = box.checked;
		notice = '';
		try {
			await api.patch(`/api/wildcards/${w.id}`, { ct_watch: on });
			w.ct_watch = on;
			notice = on ? `CT feed on for ${w.apex}, within a few minutes.` : `CT feed off for ${w.apex}, within a few minutes.`;
		} catch (err) {
			notice = `${w.apex}: ${message(err)}`;
			// Refused, the box goes back to what is stored.
			box.checked = w.ct_watch;
		}
	}

	function tone(w: Wildcard): string {
		const d = daysSince(w.last_recon_at);
		if (d === null) return 'never';
		return d > 30 ? 'stale' : 'fresh';
	}
</script>

<svelte:head><title>Wildcards · Recon</title></svelte:head>

<div class="page wide fill">
	<div class="page-head">
		<div>
			<h1>Wildcards</h1>
			<p class="num">{count(scoped.length)} {plural(scoped.length, 'wildcard')} across {count(new Set(scoped.map((w) => w.program_id)).size)} programs</p>
		</div>
		<Popover label="Scan the oldest" width={320} class="btn btn-primary">
			{#snippet trigger()}Scan the oldest{/snippet}
			{#snippet children(close)}
				<form class="oldest" onsubmit={(e) => scanOldest(e, close)}>
					<label for="n">How many wildcards</label>
					<input id="n" class="input num" type="number" inputmode="numeric" min="1" max="500" required bind:value={oldest} />
					<p class="muted small">
						Taken from the {count(waiting.length)} the table shows and that are not in flight, the oldest recon first. A recon sends traffic to its targets.
					</p>
					<button class="btn btn-primary" type="submit" disabled={busy || toScan === 0}>
						{busy ? 'Queuing…' : `Queue ${toScan} ${plural(toScan, 'recon')}`}
					</button>
				</form>
			{/snippet}
		</Popover>
	</div>

	<div class="toolbar">
		<label class="sr-only" for="find">Find a wildcard</label>
		<input id="find" class="input find" type="search" placeholder="Find a wildcard" bind:value={text} oninput={() => setParams({ q: text })} />
		<div role="group" aria-label="Filter" class="seg-group">
			{#each filters as [k, name] (k)}
				<button class="seg" type="button" aria-pressed={filter === k} onclick={() => setParams({ show: k === 'all' ? '' : k })}>
					{name} <span class="num">{count(scoped.filter((w) => shown(w, k)).length)}</span>
				</button>
			{/each}
		</div>
		<Combobox id="program" label="Program" placeholder="Every program" options={programOptions} bind:value={() => program, (v) => v !== program && setParams({ program: v })} />
		<label class="sr-only" for="platform">Platform</label>
		<select id="platform" class="select" value={platform} onchange={(e) => setParams({ platform: e.currentTarget.value })}>
			<option value="">Every platform</option>
			{#each platforms as p (p)}<option value={p}>{p}</option>{/each}
		</select>
	</div>

	{#if notice}<p class="notice" role="status">{notice}</p>{/if}
	{#if error}<p class="error" role="alert">{error}</p>{/if}

	<div class="table-wrap">
		<table class="stack">
			<thead>
				<tr>
					<SortHeader name="apex" label="Wildcard" {sort} {onsort} />
					<SortHeader name="program" label="Program" {sort} {onsort} />
					<SortHeader name="last" label="Last recon" {sort} {onsort} />
					<SortHeader name="assets" label="Assets" {sort} {onsort} end down />
					<th scope="col">Auto-scan</th>
					<SortHeader name="ct" label="Certificate feed" {sort} {onsort} down />
					<th scope="col"><span class="sr-only">Action</span></th>
				</tr>
			</thead>
			<tbody>
				{#each rows as w (w.id)}
					{@const run = inFlight.get(w.id)}
					<tr>
						<td class="mono strong">*.{w.apex}</td>
						<td><a class="plain" href="/programs/{w.program_id}">{w.program_name}</a></td>
						<td class="num {tone(w)}" data-label="Last recon" title={w.last_recon_at ? dateTime(w.last_recon_at) : ''}>{ago(w.last_recon_at)}</td>
						<td class="num end" data-label="Assets">
							{#if w.assets_found}<a class="plain" href={searchURL('apex:' + w.apex, 'hosts')}>{count(w.assets_found)}</a>{:else}<span class="zero">0</span>{/if}
						</td>
						<td class="muted" data-label="Auto-scan" title="Follows the program, then the global default">{label(w.auto_scan)}</td>
						<td class="ct" data-label="Certificate feed">
							<label>
								<input
									type="checkbox"
									checked={w.ct_watch}
									aria-label="Watch {w.apex} in the certificate feed"
									title={w.ct_watch ? 'Watched by the certificate feed' : 'Off the certificate feed: recon and verification go on'}
									onchange={(e) => watch(w, e.currentTarget)}
								/>
								{#if !w.ct_watch}
									<span class="muted">off</span>
								{:else if !w.ct}
									<span class="muted">not watched yet</span>
								{:else if w.ct.names}
									<span class="num" title="Since {ago(w.ct.watched_since)}">
										{count(w.ct.names)} {plural(w.ct.names, 'name')}, last {ago(w.ct.last_name_at)}
									</span>
								{:else if w.ct.wildcards}
									<span class="muted" title="Only wildcard certificates since {ago(w.ct.watched_since)}: they name no host here, recon does">wildcards only</span>
								{:else}
									<span class="muted" title="Watched since {ago(w.ct.watched_since)}">nothing yet</span>
								{/if}
							</label>
							{#if w.ct_watch && w.ct?.dropped}<span class="badge warn" title="Over the hourly ceiling">{count(w.ct.dropped)} held back</span>{/if}
						</td>
						<td class="end act">
							{#if run}
								<a class="running" href="/runs/{run.id}"><span class="dot" aria-hidden="true"></span>{run.state === 'running' ? 'Running' : 'Queued'}</a>
							{:else}
								<button class="btn btn-sm" type="button" aria-label="Scan {w.apex}" onclick={() => scanOne(w)}>Scan</button>
							{/if}
						</td>
					</tr>
				{:else}
					<tr><td colspan="7" class="empty">{loaded ? 'No wildcard matches.' : 'Loading…'}</td></tr>
				{/each}
			</tbody>
		</table>
	</div>
</div>

<style>
	.find {
		width: 220px;
	}
	.oldest {
		display: flex;
		flex-direction: column;
		gap: 8px;
		padding: 10px;
	}
	.oldest label {
		font-size: 13px;
		color: var(--muted);
	}
	.oldest .btn {
		justify-content: center;
		margin-top: 4px;
	}
	.ct {
		font-size: 12px;
	}
	.ct label {
		display: inline-flex;
		align-items: center;
		gap: 8px;
		cursor: pointer;
	}
	.ct input {
		margin: 0;
	}
	.ct .badge {
		margin-left: 6px;
	}
	.strong {
		color: var(--text-strong);
	}
	.never {
		color: var(--warn);
	}
	.stale {
		color: var(--text-body);
	}
	.fresh {
		color: var(--muted);
	}
	.running {
		display: inline-flex;
		align-items: center;
		gap: 6px;
		min-height: 28px;
		font-size: 12px;
		font-weight: 500;
		color: var(--info-text);
		text-decoration: none;
	}
	@media (max-width: 720px) {
		.find,
		.toolbar :global(.combo) {
			width: 100%;
		}
		.ct label {
			min-height: 36px;
		}
	}
</style>
