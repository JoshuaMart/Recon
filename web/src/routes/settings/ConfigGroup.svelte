<script lang="ts">
	import { fileOnly, get, type Group, isChanged, type Origin, pieces, show, showDefault, signature, type Values, variable, written } from '#lib/config.ts';

	let { group, values, variables, open = $bindable() }: {
		group: Group;
		values: Values;
		/** Name the settings by their environment variable. */
		variables: boolean;
		open: boolean;
	} = $props();

	const places: Record<string, string> = { environment: 'Set in the environment', file: 'Set in the file' };
</script>

{#snippet broken(text: string)}{#each pieces(text) as piece, i (i)}{#if i}<wbr />{/if}{piece}{/each}{/snippet}

<details class="group" bind:open>
	<summary class="title">
		<h3>{group.title}</h3>
		<svg width="16" height="16" viewBox="0 0 16 16" fill="none" aria-hidden="true">
			<path d="M4 6l4 4 4-4" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" />
		</svg>
	</summary>
	<dl>
		{#each group.rows as r (r.key)}
			{@const v = get(values.config, r.key)}
			{@const text = show(r.kind, v)}
			{@const inFile = variables && fileOnly(values, r.key)}
			<div class="row">
				<dt>
					<span>{@render broken(r.label)}</span>
					{#if r.hint}<span class="hint">{r.hint}</span>{/if}
				</dt>
				<dd class="value">
					{#if r.kind === 'secret' || r.kind === 'flag'}
						<span class="badge {text === 'set' || text === 'on' ? 'ok' : ''}">{text}</span>
					{:else if text === 'not set'}
						<span class="muted">{text}</span>
					{:else if r.kind === 'ports'}
						<details>
							<summary class="num">{text}</summary>
							<p class="mono ports">{(v as number[]).join(' ')}</p>
						</details>
					{:else if r.kind === 'origins'}
						<ul class="origins">
							{#each v as Origin[] as o, i (i)}
								<li>
									<span>{o.name}</span>
									<span class="muted small mono">{signature(o)}</span>
								</li>
							{/each}
						</ul>
					{:else if Array.isArray(v) && v.every((x) => typeof x === 'string')}
						{#each v as line, i (i)}<span class="mono">{@render broken(line)}</span>{/each}
					{:else}
						{@const raw = written(r.kind, v)}
						<span class="num" class:mono={r.kind === 'mono'}>
							{@render broken(text)}{#if raw}{' '}<code class="raw">{raw}</code>{/if}
						</span>
					{/if}
					{#if r.kind !== 'secret' && isChanged(values, r.key)}
						{@const before = showDefault(values, r)}
						<span class="changed">{places[values.sources[r.key]] ?? 'Changed'}{before && `, default: ${before}`}</span>
					{/if}
				</dd>
				<dd class="name">
					<code class="key">{@render broken(variables && !inFile ? variable(r.key) : r.key)}</code>
					{#if inFile}<span class="hint">in the file only</span>{/if}
				</dd>
			</div>
		{/each}
	</dl>
</details>

<style>
	.group {
		border-radius: 10px;
		box-shadow: var(--ring);
		background: var(--surface);
	}
	.title {
		display: flex;
		justify-content: space-between;
		align-items: center;
		padding: 18px 24px;
		border-radius: inherit;
		list-style: none;
	}
	h3 {
		font-size: 16px;
		font-weight: 600;
		letter-spacing: -.01em;
	}
	.title::-webkit-details-marker { display: none; }
	.title svg {
		flex: none;
		color: var(--muted);
	}
	.group[open] .title svg { transform: rotate(180deg); }
	dl {
		margin: 0 24px;
		padding-bottom: 10px;
		display: flex;
		flex-direction: column;
	}
	.row {
		display: grid;
		grid-template-columns: minmax(0, 1fr) minmax(0, 1.15fr) minmax(0, 1fr);
		gap: 6px 32px;
		padding: 14px 0;
		border-top: 1px solid var(--line-soft);
	}
	dt {
		display: flex;
		flex-direction: column;
		overflow-wrap: anywhere;
		gap: 3px;
		font-size: 14px;
		color: var(--text-strong);
		min-width: 0;
	}
	/* Joined, the two underscores of a variable would read as one. */
	.key, .raw, .mono { font-variant-ligatures: none; }
	.key {
		font-family: var(--mono);
		font-size: 12px;
		line-height: 21px;
		color: var(--muted);
		overflow-wrap: anywhere;
	}
	dd {
		margin: 0;
		display: flex;
		flex-direction: column;
		gap: 3px;
		align-items: flex-start;
		font-size: 14px;
		min-width: 0;
		overflow-wrap: anywhere;
	}
	.raw {
		font-family: var(--mono);
		font-size: 13px;
		color: var(--muted);
		margin-left: 4px;
	}
	.hint, .changed {
		font-size: 13px;
		color: var(--muted);
	}
	.changed { color: var(--info-text); }
	summary {
		cursor: pointer;
	}
	.ports {
		margin: 6px 0 0;
		font-size: 13px;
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
	@media (hover: hover) {
		.title:hover { background: var(--control); }
	}
	@media (max-width: 980px) {
		dd summary { line-height: 44px; }
	}
	/* No room for three: the name goes under what it names. */
	@container (max-width: 860px) {
		.row {
			grid-template: auto 1fr / minmax(0, 1fr) minmax(0, 1fr);
			gap: 4px 24px;
		}
		.value {
			grid-column: 2;
			grid-row: 1 / 3;
		}
		.name { grid-column: 1; }
	}
	@container (max-width: 520px) {
		.title { padding: 16px 18px; }
		dl { margin: 0 18px; }
		.row { grid-template: none / minmax(0, 1fr); }
		.value, .name {
			grid-column: 1;
			grid-row: auto;
		}
	}
</style>
