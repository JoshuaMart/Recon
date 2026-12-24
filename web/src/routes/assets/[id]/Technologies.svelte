<script lang="ts">
	import { searchURL } from '#lib/links.ts';
	import { quote } from '#lib/query.ts';
	import type { Tech } from '#lib/types.ts';

	let { technologies }: { technologies: Tech[] } = $props();
</script>

<section class="panel" aria-label="Technologies">
	<h2>Technologies</h2>
	{#if technologies.length}
		<ul class="tech-list">
			{#each technologies as t (t.name)}
				<li>
					<details>
						<summary>
							<a href={searchURL('tech:' + quote(t.name))}>{t.name}</a>
							{#if t.version}<span class="mono ver">{t.version}</span>{/if}
							{#if t.category}<span class="muted cat">{t.category}</span>{/if}
						</summary>
						{#if t.cpe}<p class="mono small">{t.cpe}</p>{/if}
						{#if t.proof}<pre class="mono">{JSON.stringify(t.proof, null, 2)}</pre>{/if}
					</details>
				</li>
			{/each}
		</ul>
	{:else}
		<p class="muted">None detected. Technologies come from the Fingerprinter only.</p>
	{/if}
</section>

<style>
	.tech-list {
		list-style: none;
		margin: 0;
		padding: 0;
		display: flex;
		flex-direction: column;
		gap: 8px;
	}
	summary {
		cursor: pointer;
		display: flex;
		gap: 8px;
		align-items: baseline;
	}
	.ver {
		font-size: 12px;
		color: var(--text-body);
	}
	.cat {
		font-size: 12px;
	}
	pre {
		margin: 8px 0 0;
		padding: 10px;
		border-radius: 8px;
		background: var(--bg);
		font-size: 11px;
		overflow-x: auto;
		max-height: 240px;
	}
</style>
