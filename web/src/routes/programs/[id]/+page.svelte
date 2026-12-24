<script lang="ts">
	import { page } from '$app/state';
	import { api, ApiError, message } from '#lib/api.ts';
	import { ago, label } from '#lib/format.ts';
	import { searchURL } from '#lib/links.ts';
	import { quote } from '#lib/query.ts';
	import { scan } from '#lib/recon.ts';
	import type { Program, Rule, Wildcard } from '#lib/types.ts';
	import DeclareAssets from './DeclareAssets.svelte';
	import ProgramSettings from './ProgramSettings.svelte';
	import ScopeRules from './ScopeRules.svelte';
	import WildcardList from './WildcardList.svelte';

	interface Untracked {
		value: string;
		type: string;
		reason: string;
	}
	interface Detail extends Omit<Program, 'wildcards'> {
		rules: Rule[];
		wildcards: Wildcard[];
		untracked: Untracked[];
	}

	const id = $derived(page.params.id ?? '');

	let p = $state<Detail | null>(null);
	let error = $state('');
	let notice = $state('');
	// Only the answer to the latest read is shown.
	let ticket = 0;

	$effect(() => {
		load(id);
	});

	async function load(programID: string) {
		const t = ++ticket;
		error = '';
		try {
			const r = await api.get<Detail>(`/api/programs/${programID}`);
			if (t === ticket) p = r;
		} catch (e) {
			if (t !== ticket) return;
			error = e instanceof ApiError && e.status === 404 ? 'No program has this id.' : String(e);
		}
	}

	/** Sends an edit and loads the program again. Whether it was stored. */
	async function edit(path: string, body: Record<string, unknown>): Promise<boolean> {
		notice = '';
		try {
			await api.patch(`/api/programs/${id}${path}`, body);
		} catch (e) {
			notice = message(e);
			return false;
		}
		await load(id);
		return true;
	}

	async function scanWildcard(w: Wildcard) {
		notice = '';
		notice = await scan(w);
	}
</script>

<svelte:head><title>{p?.name ?? 'Program'} · Recon</title></svelte:head>

<div class="page">
	{#if error}
		<p class="error" role="alert">{error}</p>
	{:else if !p}
		<p class="muted">Loading…</p>
	{:else}
		<a class="back" href="/programs">← Programs</a>
		<div class="page-head">
			<div>
				<h1>{p.name}</h1>
				<p>
					{p.origin === 'manual' ? 'Manual program' : `From ScopesExtractor · ${p.platform ?? ''}${p.slug ? ' · ' + p.slug : ''}`}
					{#if p.bounty === false} · VDP{/if}
					· created {ago(p.created_at)}
					{#if p.archived_by} · archived by {p.archived_by}{/if}
				</p>
			</div>
			<div class="actions">
				<a class="btn" href={searchURL('program:' + quote(p.name))}>Search its assets</a>
			</div>
		</div>
		{#if notice}<p class="notice" role="status">{notice}</p>{/if}

		<ProgramSettings program={p} save={(body) => edit('', body)} />

		<div class="cols">
			<div class="main">
				<ScopeRules
					programID={p.id}
					rules={p.rules}
					synced={p.origin !== 'manual'}
					onclose={(r) => edit(`/rules/${r.id}`, { close: true })}
					onadded={() => load(id)}
				/>
				<DeclareAssets programID={p.id} bind:notice />
				{#if p.untracked.length}
					<section class="panel" aria-label="Untracked scopes">
						<h2>Untracked scopes</h2>
						<p class="muted small">What the platform lists that Recon does not turn into a rule.</p>
						<ul class="untracked">
							{#each p.untracked as u (u.type + ' ' + u.value)}
								<li><span class="mono">{u.value}</span> <span class="muted">{u.type} · {label(u.reason)}</span></li>
							{/each}
						</ul>
					</section>
				{/if}
			</div>

			<aside class="side">
				<WildcardList wildcards={p.wildcards} onscan={scanWildcard} />
			</aside>
		</div>
	{/if}
</div>

<style>
	.back {
		font-size: 13px;
		text-decoration: none;
		width: max-content;
	}
	.untracked {
		list-style: none;
		margin: 0;
		padding: 0;
		display: flex;
		flex-direction: column;
		gap: 8px;
		font-size: 13px;
	}
</style>
