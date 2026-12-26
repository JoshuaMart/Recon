<script lang="ts">
	import { untrack } from 'svelte';
	import { searchURL } from '#lib/links.ts';
	import { quote } from '#lib/query.ts';
	import type { Triage } from '#lib/types.ts';

	let {
		triage,
		save
	}: {
		triage: Triage;
		/** Whether the edit was stored. */
		save: (edit: Partial<Pick<Triage, 'state' | 'tags' | 'note'>>) => Promise<boolean>;
	} = $props();

	const states: [string, string][] = [
		['new', 'New'],
		['seen', 'Seen'],
		['interesting', 'Interesting'],
		['ignored', 'Ignored']
	];

	let tagDraft = $state('');
	// Typed over what was stored: an edit of the rest must not bring it back.
	let note = $state(untrack(() => triage.note ?? ''));
	let noteSaved = $state(true);

	// One edit of the tags at a time: each sends the whole list, so it is read
	// once the one before is stored.
	let tagging = Promise.resolve();
	function setTags(edit: (tags: string[]) => string[]) {
		tagging = tagging.then(async () => {
			await save({ tags: edit(triage.tags) });
		});
	}

	function addTag(e: SubmitEvent) {
		e.preventDefault();
		const t = tagDraft.trim().toLowerCase();
		if (!t) return;
		tagDraft = '';
		if (!triage.tags.includes(t)) setTags((tags) => [...tags, t]);
	}

	async function saveNote() {
		if (noteSaved) return;
		const sent = note;
		// What was typed since is still to be saved.
		if ((await save({ note: sent })) && note === sent) noteSaved = true;
	}
</script>

<section class="panel triage" aria-label="Triage">
	<div role="group" aria-label="Triage state" class="seg-group">
		{#each states as [v, l] (v)}
			<button class="seg" type="button" aria-pressed={triage.state === v} onclick={() => save({ state: v })}>{l}</button>
		{/each}
	</div>
	<ul class="tags" aria-label="Tags">
		{#each triage.tags as t (t)}
			<li class="chip">
				<a href={searchURL('tag:' + quote(t))}>{t}</a>
				<button type="button" aria-label="Remove tag {t}" onclick={() => setTags((tags) => tags.filter((x) => x !== t))}>×</button>
			</li>
		{/each}
		<li>
			<form onsubmit={addTag}>
				<label for="tag" class="sr-only">Add a tag</label>
				<input id="tag" class="input tag-input" placeholder="Add a tag" bind:value={tagDraft} />
			</form>
		</li>
	</ul>
	<div class="note">
		<label for="note" class="sr-only">Note</label>
		<textarea
			id="note"
			class="textarea"
			rows="1"
			placeholder="A note for later"
			bind:value={note}
			oninput={() => (noteSaved = false)}
			onblur={saveNote}
		></textarea>
		<span class="muted saved" aria-live="polite">{noteSaved ? '' : 'Not saved yet: saved when you leave the field'}</span>
	</div>
</section>

<style>
	.triage {
		flex-direction: row;
		flex-wrap: wrap;
		align-items: center;
		gap: 12px 20px;
	}
	.tags {
		list-style: none;
		margin: 0;
		padding: 0;
		display: flex;
		gap: 6px;
		flex-wrap: wrap;
		align-items: center;
	}
	.tags .chip a {
		color: inherit;
		text-decoration: none;
	}
	.tags .chip button {
		border: 0;
		background: transparent;
		color: var(--faint);
		cursor: pointer;
		font-size: 14px;
		padding: 0 2px;
	}
	.tag-input {
		height: 26px;
		width: 120px;
		font-size: 12px;
	}
	.note {
		position: relative;
		flex: 1 1 280px;
		display: flex;
	}
	.note .textarea {
		flex: 1;
		/* As tall as what is written, where the browser can. */
		field-sizing: content;
		min-height: 36px;
		max-height: 240px;
	}
	/* In the padding of the panel: typing moves nothing. */
	.saved {
		position: absolute;
		top: 100%;
		right: 0;
		font-size: 11px;
		line-height: 16px;
	}
</style>
