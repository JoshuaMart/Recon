<script lang="ts">
	import { page } from '$app/state';
	import { api, ApiError, message } from '#lib/api.ts';
	import { ago, displayKey, label } from '#lib/format.ts';
	import type { Asset, AssetChange, Program, Screenshot, Triage } from '#lib/types.ts';
	import { refreshUnseen } from '#lib/unseen.svelte.ts';
	import Lifecycle from '#lib/components/Lifecycle.svelte';
	import Status from '#lib/components/Status.svelte';
	import Checks from './Checks.svelte';
	import Children from './Children.svelte';
	import CurrentState from './CurrentState.svelte';
	import Headers from './Headers.svelte';
	import Lineage from './Lineage.svelte';
	import PageLoads from './PageLoads.svelte';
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
	const cur = $derived(data?.current);
	// What a browser can be sent to: the rest has no page, so no render, no
	// technology and no screenshot to miss.
	const web = $derived(asset?.kind === 'url' || (asset?.kind === 'service' && cur?.http_state != null));
	const loads = $derived(!!(cur?.external_hosts?.length || cur?.web_sockets?.length || cur?.cookie_names?.length));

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
	{:else if !data || !asset || !cur}
		<p class="muted">Loading…</p>
	{:else}
		<a class="back" href="/" onclick={(e) => { if (history.length > 1) { e.preventDefault(); history.back(); } }}>← Back to search</a>

		<div class="page-head">
			<div class="title">
				<div class="name">
					<Status code={cur.page_status} />
					<h1 class="mono">{key}</h1>
					<Lifecycle state={cur.lifecycle} />
				</div>
				{#if cur.page_title}<p class="page-title">{cur.page_title}</p>{/if}
				{#if cur.final_url}<p class="mono to">→ {cur.final_url}</p>{/if}
				<p>
					{label(asset.kind)} in {#if program}<a href="/programs/{program.id}">{program.name}</a>{:else}…{/if}
					· {label(asset.scope)}
					· first seen {ago(asset.first_seen)}
					· last seen {ago(asset.last_seen)}
				</p>
			</div>
			<div class="actions">
				{#if url}<a class="btn" href={url} title={url} target="_blank" rel="noreferrer noopener">Open <span aria-hidden="true">↗</span></a>{/if}
				<button class="btn" type="button" onclick={() => action('probe')}>Probe now</button>
				{#if web}<button class="btn btn-primary" type="button" onclick={() => action('render')}>Render now</button>{/if}
			</div>
		</div>
		{#if notice}<p class="notice" role="status">{notice}</p>{/if}

		<TriagePanel triage={data.triage} save={triage} />

		<div class="cols">
			<div class="main">
				<div class="overview" class:alone={!shots.length}>
					{#if shots.length}<Screenshots {shots} {key} />{/if}
					<CurrentState {cur} {web} />
				</div>
				{#if data.children.length}<Children assets={data.children} />{/if}
				{#if web}<Technologies technologies={data.technologies} />{/if}
				{#if cur.header_names?.length}<Headers {cur} />{/if}
				<Timeline {changes} />
			</div>

			<aside class="side">
				{#if data.pivots.length}<Pivots pivots={data.pivots} />{/if}
				{#if loads}<PageLoads {cur} />{/if}
				<Checks {cur} layers={data.layers} {web} />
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
	.page-head {
		align-items: flex-start;
	}
	.title {
		flex: 1 1 480px;
		min-width: 0;
	}
	.name {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: 6px 10px;
	}
	.name h1 {
		min-width: 0;
		font-size: 22px;
		overflow-wrap: anywhere;
		text-wrap: wrap;
	}
	.title .page-title {
		font-size: 15px;
		color: var(--text-body);
	}
	.title .to {
		overflow-wrap: anywhere;
	}
	.actions {
		display: flex;
		flex-wrap: wrap;
		gap: 8px;
	}
	.overview {
		display: grid;
		grid-template-columns: minmax(0, 1fr) minmax(0, 1fr);
		gap: 20px;
	}
	.overview.alone {
		grid-template-columns: minmax(0, 1fr);
	}
	/* Under the main column before the screenshot and the state are squeezed. */
	.cols > .main {
		flex-basis: 720px;
	}
	.cols > .side {
		flex-basis: 340px;
	}
	@media (max-width: 720px) {
		.overview {
			grid-template-columns: minmax(0, 1fr);
		}
		/* The badges share a line, over the name. */
		.name h1 {
			order: 1;
			flex: 1 0 100%;
		}
	}
</style>
