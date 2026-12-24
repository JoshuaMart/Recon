<script lang="ts">
	import { afterNavigate, goto } from '$app/navigation';
	import { onMount } from 'svelte';
	import { api, message } from '#lib/api.ts';
	import { ago, capitalize, count, dateTime, label } from '#lib/format.ts';
	import { searchURL } from '#lib/links.ts';
	import { param, setParams } from '#lib/params.ts';
	import { quote } from '#lib/query.ts';
	import { sorted } from '#lib/sort.ts';
	import type { Program } from '#lib/types.ts';
	import Popover from '#lib/components/Popover.svelte';
	import SortHeader from '#lib/components/SortHeader.svelte';

	interface Sync {
		programs?: Record<string, number>;
		[k: string]: unknown;
	}

	let programs = $state<Program[]>([]);
	let loaded = $state(false);
	const states = ['active', 'paused', 'archived', 'all'];
	const filter = $derived(param('state', states));
	const onPlatform = $derived(param('platform'));
	const sort = $derived(param('sort') || 'name');
	// Typed here first: read back from the address, a slow answer would undo a letter.
	let text = $state('');
	afterNavigate(({ type }) => {
		if (type !== 'goto') text = param('q');
	});

	let name = $state('');
	let platform = $state('');
	let error = $state('');
	let notice = $state('');
	let syncing = $state(false);

	async function load() {
		programs = (await api.get<{ programs: Program[] }>('/api/programs')).programs;
		loaded = true;
	}
	onMount(() => {
		load().catch((e) => (notice = message(e)));
	});

	const columns = {
		name: (p: Program) => p.name,
		rules: (p: Program) => p.open_rules ?? 0,
		wildcards: (p: Program) => p.wildcards ?? 0,
		updated: (p: Program) => Date.parse(p.updated_at)
	};
	// What the other filters leave, so that a state says how many it would show.
	const found = $derived(
		programs
			.filter((p) => !onPlatform || platformOf(p) === onPlatform)
			.filter((p) => !text || p.name.toLowerCase().includes(text.toLowerCase()) || (p.platform ?? '').includes(text.toLowerCase()))
	);
	const rows = $derived(sorted(sorted(found.filter((p) => filter === 'all' || p.state === filter), 'name', columns), sort, columns));
	// A manual program has no platform: it is filed under manual.
	const platformOf = (p: Program) => (p.origin === 'manual' ? 'manual' : (p.platform ?? 'unknown'));
	const platforms = $derived(
		[...new Map(programs.map((p) => [platformOf(p), 0])).keys()]
			.map((k) => [k, programs.filter((p) => platformOf(p) === k).length] as const)
			.sort((a, b) => a[0].localeCompare(b[0]))
	);
	const by = (s: string) => (s === 'all' ? found : found.filter((p) => p.state === s)).length;

	const onsort = (sort: string) => setParams({ sort: sort === 'name' ? '' : sort });

	async function create(e: SubmitEvent) {
		e.preventDefault();
		error = '';
		try {
			const p = await api.post<Program>('/api/programs', { name, ...(platform ? { platform } : {}) });
			await goto(`/programs/${p.id}`);
		} catch (err) {
			error = message(err);
		}
	}

	async function sync() {
		syncing = true;
		notice = '';
		try {
			const s = await api.post<Sync>('/api/sync');
			notice = 'Sync done: ' + Object.entries(s)
				.filter(([, v]) => typeof v === 'number')
				.map(([k, v]) => `${label(k)} ${v}`)
				.join(', ');
			await load();
		} catch (err) {
			notice = message(err);
		} finally {
			syncing = false;
		}
	}
</script>

<svelte:head><title>Programs · Recon</title></svelte:head>

<div class="page wide fill">
	<div class="page-head">
		<h1>Programs</h1>
		<div class="toolbar">
			<button class="btn" type="button" onclick={sync} disabled={syncing}>{syncing ? 'Syncing…' : 'Sync now'}</button>
			<Popover label="New program" width={340} class="btn btn-primary">
				{#snippet trigger()}New program{/snippet}
				{#snippet children()}
					<form class="create" onsubmit={create}>
						<label>Name <input class="input" bind:value={name} required placeholder="MSRC" /></label>
						<label>Platform <input class="input" bind:value={platform} placeholder="optional" /></label>
						<p class="muted small">Its scope is the rules you add next. The sync never touches it.</p>
						{#if error}<p class="error small" role="alert">{error}</p>{/if}
						<button class="btn btn-primary" type="submit" disabled={!name.trim()}>Create</button>
					</form>
				{/snippet}
			</Popover>
		</div>
	</div>

	{#if notice}<p class="notice" role="status">{notice}</p>{/if}

	<div class="toolbar">
		<label class="sr-only" for="find">Find a program</label>
		<input id="find" class="input find" type="search" placeholder="Find a program" bind:value={text} oninput={() => setParams({ q: text })} />
		<div role="group" aria-label="State" class="seg-group">
			{#each states as s (s)}
				<button class="seg" type="button" aria-pressed={filter === s} onclick={() => setParams({ state: s === 'active' ? '' : s })}>
					{capitalize(s)} <span class="num">{count(by(s))}</span>
				</button>
			{/each}
		</div>
		<label class="sr-only" for="on-platform">Platform</label>
		<select id="on-platform" class="select" value={onPlatform} onchange={(e) => setParams({ platform: e.currentTarget.value })}>
			<option value="">Every platform</option>
			{#each platforms as [p, n] (p)}<option value={p}>{p} ({n})</option>{/each}
		</select>
	</div>

	<div class="table-wrap">
		<table class="stack">
			<thead>
				<tr>
					<SortHeader name="name" label="Program" {sort} {onsort} />
					<th scope="col">Platform</th>
					<th scope="col">State</th>
					<SortHeader name="rules" label="Rules" {sort} {onsort} end down />
					<SortHeader name="wildcards" label="Wildcards" {sort} {onsort} end down />
					<th scope="col">Auto-scan</th>
					<SortHeader name="updated" label="Updated" {sort} {onsort} down />
					<th scope="col"><span class="sr-only">Assets</span></th>
				</tr>
			</thead>
			<tbody>
				{#each rows as p (p.id)}
					<tr>
						<td><a class="name" href="/programs/{p.id}">{p.name}</a>{#if p.bounty === false}<span class="badge vdp">VDP</span>{/if}</td>
						<td class="muted">{platformOf(p)}</td>
						<td><span class="badge {p.state === 'active' ? 'ok' : p.state === 'paused' ? 'warn' : ''}">{p.state}</span></td>
						<td class="num end" data-label="Rules">{p.open_rules ?? '—'}</td>
						<td class="num end" data-label="Wildcards">
							{#if p.wildcards}<a class="plain" href="/wildcards?program={p.id}">{p.wildcards}</a>{:else}<span class="zero">{p.wildcards ?? '—'}</span>{/if}
						</td>
						<td class="muted" data-label="Auto-scan">{label(p.effective_auto_scan)}{p.auto_scan ? '' : ' (default)'}</td>
						<td class="muted num" data-label="Updated" title={dateTime(p.updated_at)}>{ago(p.updated_at)}</td>
						<td class="end act"><a class="btn btn-sm" href={searchURL('program:' + quote(p.name))} aria-label="Search the assets of {p.name}">Assets</a></td>
					</tr>
				{:else}
					<tr><td colspan="8" class="empty">{loaded ? 'No program matches.' : 'Loading…'}</td></tr>
				{/each}
			</tbody>
		</table>
	</div>
</div>

<style>
	.find {
		width: 240px;
	}
	.create {
		display: flex;
		flex-direction: column;
		gap: 12px;
		padding: 10px;
	}
	.create label {
		display: flex;
		flex-direction: column;
		gap: 5px;
		font-size: 13px;
		color: var(--muted);
	}
	.create .btn {
		justify-content: center;
	}
	.vdp {
		margin-left: 8px;
	}
	@media (max-width: 720px) {
		.find {
			width: 100%;
		}
	}
</style>
