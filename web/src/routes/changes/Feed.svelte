<script lang="ts">
	import type { Snippet } from 'svelte';
	import { byDay, parts, type Part } from '#lib/change.ts';
	import { ago, dateTime, displayKey, label } from '#lib/format.ts';
	import type { Change } from '#lib/types.ts';

	let { changes, mark, more }: {
		changes: Change[];
		/** Whether to tell the changes not seen from the others. */
		mark: boolean;
		/** Under the rows, inside what scrolls. */
		more: Snippet;
	} = $props();

	const days = $derived(byDay(changes));

	// Before the rest is a number: the asset has the whole story.
	const mostChanges = 6;
	const mostParts = 4;
	const mostValues = 3;

	const tone: Record<string, string> = {
		new_asset: 'info',
		lifecycle_changed: 'warn',
		scope_changed: 'warn',
		port_opened: 'ok',
		tech_added: 'ok',
		tech_version_changed: 'info'
	};
</script>

{#snippet values(list: string[] | undefined, sign: string, word: string)}
	{#if list?.length}
		<span class={word} title={list.join('\n')}><span class="sr-only">{word}</span><span aria-hidden="true">{sign}</span>{list.slice(0, mostValues).join(', ')}{list.length > mostValues ? ` and ${list.length - mostValues} more` : ''}</span>
	{/if}
{/snippet}

{#snippet part(p: Part)}
	<span class="part">
		{#if p.name}<span class="name">{p.name}</span>{/if}
		{@render values(p.gone, '−', 'removed')}
		{@render values(p.came, '+', 'added')}
		{#if p.from !== undefined}<span class="from" class:removed={p.to === undefined} title={p.from}>{p.from}</span>{/if}
		{#if p.from !== undefined && p.to !== undefined}<span class="arrow" aria-label="to">→</span>{/if}
		{#if p.to !== undefined}<span class="to" title={p.to}>{p.to}</span>{/if}
	</span>
{/snippet}

<div class="table-wrap">
	{#each days as d (d.day)}
		<section aria-label={d.day}>
			<h2 class="label">{d.day}</h2>
			<ul>
				{#each d.assets as m (m.first.id)}
					<li class="moves" class:seen={!m.unseen}>
						<div class="asset">
							<a class="mono" href="/assets/{m.first.asset_id}">{displayKey(m.first.asset_kind, m.first.asset_key)}</a>
							<span class="program">
								{#if mark && m.unseen}<span class="new"><span class="dot" aria-hidden="true"></span>Unseen</span>{/if}
								{m.first.program}
							</span>
						</div>
						<ul class="changes">
							{#each m.changes.slice(0, mostChanges) as c (c.id)}
								{@const ps = parts(c)}
								<li>
									<span class="kind"><span class="badge {tone[c.kind] ?? ''}">{label(c.kind)}</span></span>
									<span class="parts">
										{#each ps.slice(0, mostParts) as p, i (i)}{@render part(p)}{/each}
										{#if ps.length > mostParts}<span class="faint">and {ps.length - mostParts} more</span>{/if}
									</span>
								</li>
							{/each}
							{#if m.changes.length > mostChanges}
								<li class="faint">and {m.changes.length - mostChanges} more changes</li>
							{/if}
						</ul>
						<time class="num" datetime={m.first.at} title={dateTime(m.first.at)}>{ago(m.first.at)}</time>
					</li>
				{/each}
			</ul>
		</section>
	{/each}
	{@render more()}
</div>

<style>
	ul {
		list-style: none;
		margin: 0;
		padding: 0;
	}
	h2 {
		position: sticky;
		top: 0;
		z-index: 1;
		padding: 10px 16px;
		background: var(--raised);
	}
	.moves {
		display: grid;
		grid-template-columns: minmax(0, 1fr) minmax(0, 2fr) 110px;
		gap: 8px 24px;
		padding: 14px 16px;
		border-bottom: 1px solid var(--line-soft);
	}
	.asset {
		display: flex;
		flex-direction: column;
		gap: 3px;
		min-width: 0;
	}
	.asset a {
		width: fit-content;
		font-size: 13px;
		font-weight: 500;
		color: var(--text-strong);
		text-decoration: none;
		overflow-wrap: anywhere;
	}
	.seen .asset a {
		color: var(--muted);
	}
	.program,
	time,
	.faint {
		font-size: 12px;
		color: var(--faint);
	}
	time {
		text-align: end;
	}
	.new {
		display: inline-flex;
		align-items: center;
		gap: 5px;
		margin-right: 8px;
		font-weight: 500;
		color: var(--info-text);
	}
	.changes {
		display: flex;
		flex-direction: column;
		gap: 7px;
		min-width: 0;
	}
	.changes li {
		display: grid;
		grid-template-columns: 150px minmax(0, 1fr);
		gap: 4px 12px;
		align-items: start;
	}
	.changes li.faint {
		display: block;
	}
	.parts {
		display: flex;
		flex-wrap: wrap;
		gap: 2px 18px;
		min-width: 0;
		padding-top: 1px;
		font-size: 12px;
	}
	.part {
		display: inline-flex;
		flex-wrap: wrap;
		gap: 0 7px;
		max-width: 100%;
		min-width: 0;
		font-family: var(--mono);
		color: var(--text-body);
	}
	.part > :not(.sr-only) {
		max-width: 100%;
		overflow: hidden;
		text-overflow: ellipsis;
		white-space: nowrap;
	}
	.name {
		font-family: var(--sans);
		color: var(--faint);
	}
	.from,
	.arrow {
		color: var(--muted);
	}
	.added {
		color: var(--ok-text);
	}
	.removed {
		color: var(--bad);
	}
	@media (hover: hover) {
		.asset a:hover {
			color: var(--accent-text);
		}
	}
	@media (max-width: 980px) {
		.moves {
			grid-template-columns: minmax(0, 1fr) auto;
		}
		.changes {
			grid-row: 2;
			grid-column: 1 / -1;
		}
	}
	@media (max-width: 720px) {
		h2 {
			position: static;
		}
		.moves {
			grid-template-columns: minmax(0, 1fr);
		}
		.changes {
			grid-row: 3;
		}
		time {
			margin-top: -5px;
			text-align: start;
		}
		.changes li {
			grid-template-columns: minmax(0, 1fr);
		}
	}
</style>
