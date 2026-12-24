<script lang="ts">
	import { ago, displayKey, plural, splitTech } from '#lib/format.ts';
	import type { Row } from '#lib/types.ts';
	import Lifecycle from '#lib/components/Lifecycle.svelte';
	import Shot from '#lib/components/Shot.svelte';
	import Status from '#lib/components/Status.svelte';

	let { rows, layout }: { rows: Row[]; layout: string } = $props();

	const key = (r: Row) => displayKey(r.kind, r.key);
</script>

{#if layout === 'list'}
	{#each rows as r (r.asset_id)}
		<a class="row" href="/assets/{r.asset_id}">
			<Shot thumb={r.thumbnail} />
			<div class="row-main">
				<div class="row-top">
					<span class="mono key">{key(r)}</span>
					<Status code={r.status_code} />
					{#if r.triage === 'new'}<span class="new"><span class="dot" aria-hidden="true"></span>New</span>{/if}
					{#if r.triage === 'interesting'}<span class="badge info">Interesting</span>{/if}
					{#if r.lifecycle !== 'active'}<Lifecycle state={r.lifecycle} />{/if}
				</div>
				{#if r.title}<p class="title">{r.title}</p>{/if}
				{#if r.final_url}<p class="mono final">→ {r.final_url}</p>{/if}
				{#if r.services?.length}
					<p class="mono final">{r.services.length} {plural(r.services.length, 'service')}: {r.services.slice(0, 6).join(' · ')}</p>
				{/if}
				{#if r.technologies.length}
					<ul class="techs" aria-label="Technologies">
						{#each r.technologies as t (t)}
							{@const tv = splitTech(t)}
							<li class="chip">{tv.name}{#if tv.version}<span class="ver">{tv.version}</span>{/if}</li>
						{/each}
					</ul>
				{/if}
				<p class="meta">
					<span>{r.program}</span>
					{#if r.cdn || r.waf}<span>{[r.cdn, r.waf].filter(Boolean).join(' · ')}</span>{/if}
					{#if r.server}<span class="mono">{r.server}</span>{/if}
					<span>first seen {ago(r.first_seen)}</span>
				</p>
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
						<Status code={r.status_code} />
					</div>
					<p class="title small">{r.title ?? ''}</p>
				</div>
			</a>
		{/each}
	</div>
{/if}

<style>
	.row {
		display: flex;
		gap: 16px;
		padding: 12px;
		border-radius: 10px;
		text-decoration: none;
		color: inherit;
	}
	.row-main {
		flex: 1 1 auto;
		min-width: 0;
		display: flex;
		flex-direction: column;
		gap: 6px;
	}
	.row-top {
		display: flex;
		gap: 10px;
		align-items: center;
		flex-wrap: wrap;
	}
	.key {
		font-size: 14px;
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
		font-size: 14px;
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
		margin: 0;
		display: flex;
		gap: 4px 14px;
		flex-wrap: wrap;
		font-size: 12px;
		color: var(--faint);
	}
	.grid {
		display: grid;
		grid-template-columns: repeat(auto-fill, minmax(260px, 1fr));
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
	@media (max-width: 720px) {
		.row :global(img),
		.row :global(.none) {
			display: none;
		}
	}
</style>
