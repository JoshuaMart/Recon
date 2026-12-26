<script lang="ts">
	import { ago, dateTime, displayKey, plural, splitTech } from '#lib/format.ts';
	import type { Row } from '#lib/types.ts';
	import Lifecycle from '#lib/components/Lifecycle.svelte';
	import Shot from '#lib/components/Shot.svelte';
	import Status from '#lib/components/Status.svelte';

	let { rows, layout, view }: { rows: Row[]; layout: string; view: string } = $props();

	// Chips in a row before the rest is a number.
	const most = 5;

	const key = (r: Row) => displayKey(r.kind, r.key);
</script>

{#if layout === 'list'}
	{#if rows.length}
		<div class="head label" aria-hidden="true">
			<span></span>
			<span>{view === 'hosts' ? 'Host' : 'Service'}</span>
			<span>Status</span>
			<span>{view === 'hosts' ? 'Matching services' : 'Technologies'}</span>
			<span>Network</span>
			<span>Program</span>
			<span class="seen">First seen</span>
		</div>
	{/if}
	{#each rows as r (r.asset_id)}
		<a class="row" href="/assets/{r.asset_id}">
			<div class="shot-cell"><Shot thumb={r.thumbnail} width={112} /></div>
			<div class="asset">
				<div class="row-top">
					<span class="mono key">{key(r)}</span>
					{#if r.triage === 'new'}<span class="new"><span class="dot" aria-hidden="true"></span>New</span>{/if}
					{#if r.triage === 'interesting'}<span class="badge info">Interesting</span>{/if}
				</div>
				{#if r.page_title}<p class="title">{r.page_title}</p>{/if}
				{#if r.final_url}<p class="mono final">→ {r.final_url}</p>{/if}
			</div>
			<div class="state">
				<Status code={r.page_status} probe={r.status_code} />
				{#if r.lifecycle !== 'active'}<Lifecycle state={r.lifecycle} />{/if}
			</div>
			<div class="has">
				{#if r.services?.length}
					<p class="mono final" title={r.services.join('\n')}>
						{#each r.services.slice(0, 3) as s (s)}<span>{displayKey('service', s)}</span>{/each}
						{#if r.services.length > 3}<span>and {r.services.length - 3} more {plural(r.services.length - 3, 'service')}</span>{/if}
					</p>
				{/if}
				{#if r.technologies.length}
					<ul class="techs" aria-label="Technologies">
						{#each r.technologies.slice(0, most) as t (t)}
							{@const tv = splitTech(t)}
							<li class="chip">{tv.name}{#if tv.version}<span class="ver">{tv.version}</span>{/if}</li>
						{/each}
						{#if r.technologies.length > most}
							<li class="chip" title={r.technologies.slice(most).join(', ')}>+{r.technologies.length - most}</li>
						{/if}
					</ul>
				{/if}
			</div>
			<div class="meta">
				<span class="net">
					{#if r.cdn || r.waf}<span>{[r.cdn, r.waf].filter(Boolean).join(' · ')}</span>{/if}
					{#if r.server}<span class="mono">{r.server}</span>{/if}
				</span>
				<span class="program">{r.program}</span>
				<time class="seen" datetime={r.first_seen} title={dateTime(r.first_seen)}><span class="when">first seen{' '}</span>{ago(r.first_seen)}</time>
			</div>
		</a>
	{/each}
{:else}
	<div class="grid">
		{#each rows as r (r.asset_id)}
			<a class="card" href="/assets/{r.asset_id}">
				<Shot thumb={r.thumbnail} width={320} />
				<div class="card-body">
					<div class="row-top">
						<span class="mono key small">{key(r)}</span>
						<Status code={r.page_status} probe={r.status_code} />
					</div>
					<p class="title small">{r.page_title ?? ''}</p>
				</div>
			</a>
		{/each}
	</div>
{/if}

<style>
	.head {
		display: none;
	}
	.row {
		display: grid;
		grid-template: 'shot asset state' 'shot has has' 'shot meta meta' 1fr / auto minmax(0, 1fr) auto;
		gap: 8px 16px;
		padding: 12px 8px;
		border-top: 1px solid var(--line-soft);
		text-decoration: none;
		color: inherit;
	}
	.shot-cell { grid-area: shot; }
	.asset {
		grid-area: asset;
		min-width: 0;
		display: flex;
		flex-direction: column;
		gap: 3px;
	}
	.state {
		grid-area: state;
		display: flex;
		flex-wrap: wrap;
		gap: 6px;
		align-content: start;
	}
	.has {
		grid-area: has;
		min-width: 0;
	}
	.has:empty { display: none; }
	.has .final {
		display: flex;
		flex-direction: column;
		gap: 2px;
	}
	.has .final span {
		overflow: hidden;
		text-overflow: ellipsis;
	}
	.row-top {
		display: flex;
		gap: 10px;
		align-items: center;
		flex-wrap: wrap;
	}
	.net {
		display: contents;
	}
	.key {
		font-size: 13.5px;
		font-weight: 500;
		color: var(--text-strong);
		overflow-wrap: anywhere;
	}
	.key.small {
		font-size: 12px;
	}
	.new {
		display: inline-flex;
		align-items: center;
		gap: 5px;
		font-size: 12px;
		font-weight: 500;
		color: var(--info-text);
	}
	.title {
		margin: 0;
		font-size: 13px;
		color: var(--text-body);
		overflow: hidden;
		text-overflow: ellipsis;
		white-space: nowrap;
	}
	.title.small {
		font-size: 12px;
		min-height: 18px;
	}
	.final {
		margin: 0;
		font-size: 12px;
		color: var(--faint);
		overflow: hidden;
		text-overflow: ellipsis;
		white-space: nowrap;
	}
	.techs {
		list-style: none;
		margin: 0;
		padding: 0;
		display: flex;
		gap: 6px;
		flex-wrap: wrap;
	}
	.ver {
		color: var(--faint);
		margin-left: 2px;
	}
	.meta {
		grid-area: meta;
		display: flex;
		gap: 4px 14px;
		flex-wrap: wrap;
		font-size: 12px;
		color: var(--faint);
	}
	.grid {
		display: grid;
		grid-template-columns: repeat(auto-fill, minmax(min(260px, 100%), 1fr));
		gap: 16px;
	}
	.card {
		display: flex;
		flex-direction: column;
		gap: 8px;
		text-decoration: none;
		color: inherit;
		border-radius: 10px;
		padding: 8px;
		min-width: 0;
	}
	.card :global(img),
	.card :global(.none) {
		width: 100% !important;
		height: auto !important;
		aspect-ratio: 16 / 10;
	}
	.card-body {
		display: flex;
		flex-direction: column;
		gap: 4px;
		padding: 0 4px 4px;
		min-width: 0;
	}
	@media (hover: hover) {
		.row:hover,
		.card:hover {
			background: var(--surface);
		}
	}
	@container (max-width: 560px) {
		.row {
			grid-template: 'asset state' 'has has' 'meta meta' / minmax(0, 1fr) auto;
			padding-inline: 0;
		}
		.shot-cell { display: none; }
		.state {
			flex-direction: column;
			align-items: end;
		}
	}
	/* Room for one column per thing: the same thing is always at the same place. */
	@container (min-width: 1000px) {
		.head,
		.row {
			display: grid;
			grid-template: none / 112px minmax(0, 2.4fr) 92px minmax(0, 2fr) minmax(0, 1.1fr) minmax(0, 1fr) 104px;
			gap: 20px;
			padding-inline: 8px;
		}
		.head {
			position: sticky;
			top: 0;
			z-index: 1;
			padding-block: 8px;
			background: var(--bg);
		}
		.head + .row { border-top-color: var(--line); }
		.row > * { grid-area: auto; }
		.has:empty { display: block; }
		.meta { display: contents; }
		.net {
			display: flex;
			flex-direction: column;
			gap: 2px;
		}
		.net,
		.program,
		.row .seen {
			min-width: 0;
			font-size: 12px;
			color: var(--muted);
			overflow-wrap: anywhere;
		}
		.program { color: var(--text-body); }
		.seen { text-align: end; }
		.when { display: none; }
	}
</style>
