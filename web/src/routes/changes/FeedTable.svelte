<script lang="ts">
	import type { Snippet } from 'svelte';
	import { detail } from '#lib/change.ts';
	import { ago, dateTime, displayKey, label } from '#lib/format.ts';
	import type { Change } from '#lib/types.ts';

	let {
		changes,
		loaded,
		q,
		view,
		onall,
		more
	}: {
		changes: Change[];
		loaded: boolean;
		q: string;
		view: string;
		/** Shows the changes already seen too. */
		onall: () => void;
		/** Under the rows, inside what scrolls. */
		more: Snippet;
	} = $props();

	const tone: Record<string, string> = {
		new_asset: 'info',
		lifecycle_changed: 'warn',
		scope_changed: 'warn',
		port_opened: 'ok',
		tech_version_changed: 'info'
	};
</script>

<div class="table-wrap">
	<table>
		<thead>
			<tr>
				<th scope="col"><span class="sr-only">Unseen</span></th>
				<th scope="col">When</th>
				<th scope="col">Change</th>
				<th scope="col">Asset</th>
				<th scope="col">Program</th>
				<th scope="col">Detail</th>
			</tr>
		</thead>
		<tbody>
			{#each changes as c (c.id + c.at)}
				<tr class:seen={!c.unseen}>
					<td class="dotcell">{#if c.unseen}<span class="dot new" title="Unseen"></span><span class="sr-only">Unseen</span>{/if}</td>
					<td class="muted num nowrap" title={dateTime(c.at)}>{ago(c.at)}</td>
					<td class="nowrap">
						<span class="badge {tone[c.kind] ?? ''}">{label(c.kind)}</span>{#if c.layer}<span class="muted small"> {c.layer}</span>{/if}
					</td>
					<td><a class="mono" href="/assets/{c.asset_id}">{displayKey(c.asset_kind, c.asset_key)}</a></td>
					<td class="muted">{c.program}</td>
					<td class="mono small detail">{detail(c)}</td>
				</tr>
			{:else}
				<tr>
					<td colspan="6" class="empty">
						{#if !loaded}Loading…{:else if view === 'unseen'}Nothing unseen{q ? ' for this query' : ''}. <button type="button" class="link" onclick={onall}>Show every change</button>{:else}No change{q ? ' matches' : ' yet'}.{/if}
					</td>
				</tr>
			{/each}
		</tbody>
	</table>
	{@render more()}
</div>

<style>
	.link {
		font: inherit;
		border: 0;
		background: none;
		padding: 0;
		color: var(--accent-text);
		cursor: pointer;
		text-decoration: underline;
	}
	table {
		min-width: 900px;
	}
	.dotcell {
		width: 18px;
		padding-right: 0;
	}
	.dot.new {
		display: inline-block;
		color: var(--info);
	}
	tr.seen td {
		color: var(--muted);
	}
	.nowrap {
		white-space: nowrap;
	}
	.detail {
		color: var(--muted);
		max-width: 520px;
		overflow-wrap: anywhere;
	}
	/* A wide screen keeps the column names in view: only the rows scroll. */
	@media (min-width: 721px) {
		.table-wrap {
			flex: 1 1 auto;
			min-height: 0;
			overflow: auto;
			overscroll-behavior: contain;
		}
		th {
			position: sticky;
			top: 0;
			z-index: 1;
			background: var(--surface);
		}
	}
</style>
