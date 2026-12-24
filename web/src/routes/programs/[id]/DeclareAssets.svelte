<script lang="ts">
	import { api, message } from '#lib/api.ts';
	import { label } from '#lib/format.ts';

	interface Declared {
		entry: string;
		created: boolean;
		scope?: string;
		error?: string;
	}

	let { programID, notice = $bindable() }: { programID: string; notice: string } = $props();

	let entries = $state('');
	let declared = $state<Declared[]>([]);
	let declaring = $state(false);

	async function declare(e: SubmitEvent) {
		e.preventDefault();
		declaring = true;
		try {
			// Once each: the answers are listed by entry.
			const list = [...new Set(entries.split(/[\s,]+/).filter(Boolean))];
			declared = (await api.post<{ entries: Declared[] }>(`/api/programs/${programID}/assets`, { entries: list })).entries;
			entries = '';
		} catch (err) {
			notice = message(err);
		} finally {
			declaring = false;
		}
	}
</script>

<section class="panel" aria-label="Add hosts and URLs">
	<h2>Add hosts and URLs</h2>
	<form class="declare" onsubmit={declare}>
		<label class="sr-only" for="entries">Hosts and URLs, one per line</label>
		<textarea id="entries" class="textarea mono" rows="4" placeholder={'app.example.com\nhttps://example.com/admin'} bind:value={entries}></textarea>
		<button class="btn" type="submit" disabled={declaring || !entries.trim()}>Add and probe</button>
	</form>
	{#if declared.length}
		<ul class="declared">
			{#each declared as d (d.entry)}
				<li>
					<span class="mono">{d.entry}</span>
					{#if d.error}<span class="badge bad">{d.error}</span>
					{:else}<span class="badge {d.scope === 'in_scope' ? 'ok' : 'warn'}">{label(d.scope ?? '')}</span>
						<span class="muted">{d.created ? 'new' : 'already known'}</span>{/if}
				</li>
			{/each}
		</ul>
	{/if}
</section>

<style>
	.declare {
		display: flex;
		gap: 8px;
		flex-wrap: wrap;
		align-items: flex-start;
	}
	.declare textarea {
		flex: 1 1 320px;
	}
	.declared {
		list-style: none;
		margin: 0;
		padding: 0;
		display: flex;
		flex-direction: column;
		gap: 8px;
		font-size: 13px;
	}
	.declared li {
		display: flex;
		gap: 8px;
		align-items: center;
		flex-wrap: wrap;
	}
</style>
