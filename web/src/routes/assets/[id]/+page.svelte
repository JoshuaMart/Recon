<script lang="ts">
	import { page } from '$app/state';
	import { api, ApiError, message } from '#lib/api.ts';
	import { ago, displayKey, label } from '#lib/format.ts';
	import type { Asset, AssetChange, Program, Screenshot, Triage } from '#lib/types.ts';
	import { refreshUnseen } from '#lib/unseen.svelte.ts';
	import Lifecycle from '#lib/components/Lifecycle.svelte';
	import Children from './Children.svelte';
	import CurrentState from './CurrentState.svelte';
	import Lineage from './Lineage.svelte';
	import Pivots from './Pivots.svelte';
	import Screenshots from './Screenshots.svelte';
	import Technologies from './Technologies.svelte';
	import Timeline from './Timeline.svelte';
	import TriagePanel from './TriagePanel.svelte';

	const id = $derived(page.params.id ?? '');

	let data = $state<Asset | null>(null);
	let program = $state<Program | null>(null);
	let changes = $state<AssetChange[]>([]);
	let shots = $state<Screenshot[]>([]);
	let error = $state('');
	let notice = $state('');
	// From one asset to another, only the answer for the last one is shown.
	let ticket = 0;

	$effect(() => {
		load(id);
	});

	async function load(assetID: string) {
		const t = ++ticket;
		error = '';
		notice = '';
		data = null;
		program = null;
		try {
			const [a, c, s] = await Promise.all([
				api.get<Asset>(`/api/assets/${assetID}`),
				api.get<{ changes: AssetChange[] }>(`/api/assets/${assetID}/changes`),
				api.get<{ screenshots: Screenshot[] }>(`/api/assets/${assetID}/screenshots`)
			]);
			if (t !== ticket) return;
			data = a;
			changes = c.changes;
			shots = s.screenshots;
			// Opening it is what seen means: its changes so far stop being unseen.
			triage({ seen: true }).then(refreshUnseen);
			api.get<Program>(`/api/programs/${a.asset.program_id}`).then((p) => {
				if (t === ticket) program = p;
			});
		} catch (e) {
			if (t !== ticket) return;
			error = e instanceof ApiError && e.status === 404 ? 'No asset has this id.' : String(e);
		}
	}

	/** Whether the edit was stored. */
	async function triage(edit: Partial<Triage> | { seen: true }): Promise<boolean> {
		if (!data) return false;
		// Kept: another asset may be open when the answer comes.
		const edited = data;
		try {
			edited.triage = await api.patch<Triage>(`/api/assets/${edited.asset.id}/triage`, edit);
			return true;
		} catch (e) {
			if (data === edited) notice = message(e);
			return false;
		}
	}

	async function action(kind: 'render' | 'probe') {
		notice = '';
		try {
			const r = await api.post<{ queued: boolean; reason?: string }>(`/api/assets/${id}/${kind}`);
			if (!r.queued) notice = `Nothing queued: ${r.reason}.`;
			else if (kind === 'render') notice = 'Render queued ahead of everything else.';
			else notice = 'Probe due now: the next verification run takes it.';
		} catch (e) {
			notice = String(e);
		}
	}

	const asset = $derived(data?.asset);
	const key = $derived(asset ? displayKey(asset.kind, asset.key) : '');
	const url = $derived(data ? address(data) : '');

	/** Where a browser opens it, empty for what is not on the web. */
	function address({ asset, current: cur }: Asset): string {
		if (asset.kind === 'url') return asset.key;
		if (asset.kind !== 'service' || !cur.scheme) return '';
		const isDefault = (cur.scheme === 'https' && cur.port === 443) || (cur.scheme === 'http' && cur.port === 80);
		return `${cur.scheme}://${cur.host}${isDefault ? '' : ':' + cur.port}/`;
	}
</script>

<svelte:head><title>{key || 'Asset'} · Recon</title></svelte:head>

<div class="page">
	{#if error}
		<p class="error" role="alert">{error}</p>
	{:else if !data || !asset}
		<p class="muted">Loading…</p>
	{:else}
		<a class="back" href="/" onclick={(e) => { if (history.length > 1) { e.preventDefault(); history.back(); } }}>← Back to search</a>

		<div class="page-head">
			<div class="title">
				<h1 class="mono">{key}</h1>
				<p>
					{label(asset.kind)} in
					{#if program}<a href="/programs/{program.id}">{program.name}</a>{:else}…{/if}
					· {label(asset.scope)}
					· <Lifecycle state={data.current.lifecycle} />
					· first seen {ago(asset.first_seen)}, last seen {ago(asset.last_seen)}
				</p>
				{#if url}<p><a class="mono" href={url} target="_blank" rel="noreferrer noopener">{url}</a></p>{/if}
			</div>
			<div class="actions">
				<button class="btn" type="button" onclick={() => action('probe')}>Probe now</button>
				<button class="btn btn-primary" type="button" onclick={() => action('render')}>Render now</button>
			</div>
		</div>
		{#if notice}<p class="notice" role="status">{notice}</p>{/if}

		<TriagePanel triage={data.triage} save={triage} />

		<div class="cols">
			<div class="main">
				<Screenshots {shots} {key} canRender={asset.kind === 'service' || asset.kind === 'url'} />
				<Technologies technologies={data.technologies} />
				{#if data.children.length}<Children assets={data.children} />{/if}
				<Timeline {changes} />
			</div>

			<aside class="side">
				<CurrentState cur={data.current} layers={data.layers} />
				{#if data.pivots.length}<Pivots pivots={data.pivots} />{/if}
				<Lineage {asset} />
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
	.title {
		min-width: 0;
	}
	.title h1 {
		font-size: 22px;
		overflow-wrap: anywhere;
	}
	.title p {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: 0 6px;
	}
	.actions {
		display: flex;
		gap: 8px;
	}
</style>
