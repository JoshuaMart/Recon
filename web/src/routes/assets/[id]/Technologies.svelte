<script lang="ts">
	import { evidence } from '#lib/format.ts';
	import { searchURL } from '#lib/links.ts';
	import { quote } from '#lib/query.ts';
	import type { Tech } from '#lib/types.ts';

	let { technologies }: { technologies: Tech[] } = $props();

	let open = $state<string | null>(null);
</script>

<section class="panel" aria-label="Technologies">
	<h2>Technologies</h2>
	{#if technologies.length}
		<ul>
			{#each technologies as t (t.name)}
				{@const proof = evidence(t.proof)}
				<li>
					<a class="name" href={searchURL('tech:' + quote(t.name))}>{t.name}</a>
					<span class="mono ver">{t.version ?? ''}</span>
					<span class="cat">{t.category ?? ''}</span>
					{#if proof.length || t.cpe}
						<button type="button" aria-expanded={open === t.name} aria-label="Proof of {t.name}" onclick={() => (open = open === t.name ? null : t.name)}>
							<span class="mono first">{proof[0]?.value ?? t.cpe}</span>
							{#if proof.length > 1}<span class="num">+{proof.length - 1}</span>{/if}
							<svg viewBox="0 0 12 12" width="12" height="12" aria-hidden="true"><path d="M3 4.5 6 7.5 9 4.5" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round" /></svg>
						</button>
					{/if}
					{#if open === t.name}
						<dl class="kv proof">
							{#each proof as p, i (i)}<dt>{p.from}</dt><dd class="mono">{p.value}</dd>{/each}
							{#if t.cpe}<dt>CPE</dt><dd class="mono">{t.cpe}</dd>{/if}
						</dl>
					{/if}
				</li>
			{/each}
		</ul>
	{:else}
		<p class="muted small">None detected. Technologies come from the Fingerprinter only.</p>
	{/if}
</section>

<style>
	ul {
		list-style: none;
		margin: 0;
		padding: 0;
		font-size: 13px;
	}
	li {
		display: grid;
		grid-template-columns: minmax(0, 3fr) minmax(0, 1.5fr) minmax(0, 3fr) minmax(0, 6fr);
		gap: 0 16px;
		align-items: center;
		min-height: 32px;
		border-top: 1px solid var(--line-soft);
	}
	li:first-child {
		border-top: 0;
	}
	.name {
		width: fit-content;
		font-weight: 500;
		color: var(--text-strong);
		text-decoration: none;
	}
	.ver {
		font-size: 12px;
		color: var(--text-body);
		overflow-wrap: anywhere;
	}
	.cat {
		font-size: 12px;
		color: var(--muted);
	}
	button {
		display: flex;
		align-items: center;
		gap: 8px;
		min-width: 0;
		min-height: 32px;
		padding: 0;
		border: 0;
		background: transparent;
		font: inherit;
		font-size: 12px;
		text-align: start;
		color: var(--faint);
		cursor: pointer;
	}
	.first {
		flex: 1;
		min-width: 0;
		overflow: hidden;
		text-overflow: ellipsis;
		white-space: nowrap;
	}
	svg {
		flex: none;
	}
	button[aria-expanded='true'] svg {
		rotate: 180deg;
	}
	.proof {
		grid-column: 1 / -1;
		margin: 4px 0 12px;
		padding: 10px 12px;
		border-radius: 8px;
		background: var(--bg);
		font-size: 12px;
	}
	@media (hover: hover) {
		.name:hover {
			color: var(--accent-text);
		}
		button:hover {
			color: var(--text-body);
		}
	}
	@media (max-width: 720px) {
		li {
			grid-template-columns: auto auto minmax(0, 1fr);
			padding: 6px 0;
		}
		.cat {
			text-align: end;
		}
		button {
			grid-column: 1 / -1;
		}
	}
</style>
