<script lang="ts">
	import { type Config, get, goDuration, type Group } from '#lib/config.ts';
	import { label } from '#lib/format.ts';

	let { group, config }: { group: Group; config: Config } = $props();

	interface Origin {
		name: string;
		server?: string;
		title?: string;
		statuses?: number[];
	}

	/** What tells a dead origin from a live one. */
	const signature = (o: Origin) =>
		[o.server && `server ${o.server}`, o.title && `title ${o.title}`, o.statuses?.length && o.statuses.join(', ')].filter(Boolean).join(' · ');
</script>

<section class="panel" aria-label={group.title}>
	<h2>{group.title}</h2>
	<dl>
		{#each group.rows as r (r.key)}
			{@const v = get(config, r.key)}
			<div class="row">
				<dt>
					<span>{r.label}</span>
					<code class="key" title="{r.key} in the config">{r.key}</code>
				</dt>
				<dd>
					{#if r.kind === 'secret'}
						<span class="badge {v?.set ? 'ok' : 'warn'}">{v?.set ? 'set' : 'not set'}</span>
					{:else if r.kind === 'flag'}
						<span class="badge {v ? 'ok' : ''}">{v ? 'on' : 'off'}</span>
					{:else if r.kind === 'share'}
						<span class="num">{Math.round(Number(v) * 100)}%</span>
					{:else if r.kind === 'duration'}
						<span class="num" title={String(v)}>{goDuration(String(v))}</span>
					{:else if r.kind === 'ports'}
						<details>
							<summary class="num">{(v as number[]).length} ports</summary>
							<p class="mono ports">{(v as number[]).join(' ')}</p>
						</details>
					{:else if r.kind === 'origins'}
						{#if v?.length}
							<ul class="origins">
								{#each v as Origin[] as o, i (i)}
									<li>
										<span>{o.name}</span>
										<span class="muted small mono">{signature(o)}</span>
									</li>
								{/each}
							</ul>
						{:else}—{/if}
					{:else if v === '' || v === null || v === undefined || (Array.isArray(v) && !v.length)}
						<span class="muted">not set</span>
					{:else}
						<span class:mono={r.kind === 'mono'}>{r.kind === 'text' ? label(String(v)) : Array.isArray(v) ? v.join(', ') : typeof v === 'object' ? JSON.stringify(v) : String(v)}</span>
					{/if}
					{#if r.hint}<span class="hint">{r.hint}</span>{/if}
				</dd>
			</div>
		{/each}
	</dl>
</section>

<style>
	dl {
		margin: 0;
		display: flex;
		flex-direction: column;
	}
	.row {
		display: grid;
		grid-template-columns: minmax(140px, 0.9fr) 1.1fr;
		gap: 4px 16px;
		padding: 9px 0;
		border-top: 1px solid var(--line-soft);
	}
	.row:first-child {
		border-top: 0;
		padding-top: 0;
	}
	dt {
		display: flex;
		flex-direction: column;
		gap: 1px;
		font-size: 13px;
		color: var(--text-body);
		min-width: 0;
	}
	.key {
		font-family: var(--mono);
		font-size: 11px;
		color: var(--faint);
		overflow: hidden;
		text-overflow: ellipsis;
		white-space: nowrap;
	}
	dd {
		margin: 0;
		display: flex;
		flex-direction: column;
		gap: 2px;
		align-items: flex-start;
		font-size: 13px;
		min-width: 0;
		overflow-wrap: anywhere;
	}
	.hint {
		font-size: 12px;
		color: var(--faint);
	}
	summary {
		cursor: pointer;
	}
	.ports {
		margin: 6px 0 0;
		font-size: 12px;
		color: var(--muted);
		word-spacing: 4px;
	}
	.origins {
		list-style: none;
		margin: 0;
		padding: 0;
		display: flex;
		flex-direction: column;
		gap: 4px;
	}
	.origins li {
		display: flex;
		flex-direction: column;
	}
	@media (max-width: 520px) {
		.row {
			grid-template-columns: 1fr;
		}
	}
</style>
