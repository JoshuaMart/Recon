<script lang="ts">
	import { message } from '#lib/api.ts';

	// Loads the next page before the bottom is reached, in whichever container
	// scrolls. The button stays for the keyboard, and after a page that failed.
	let { onmore }: { onmore: () => Promise<void> } = $props();

	let el: HTMLElement;
	let busy = $state(false);
	let error = $state('');

	// How far below the visible area a page is already asked for.
	const ahead = 800;

	async function load() {
		if (busy) return;
		busy = true;
		error = '';
		try {
			await onmore();
		} catch (e) {
			error = message(e);
		} finally {
			busy = false;
		}
	}

	function check() {
		// Not after a failure: asked again at once, it would hammer an API that is down.
		if (!busy && !error && el && el.getBoundingClientRect().top < innerHeight + ahead) load();
	}

	$effect(() => {
		if (busy) return;
		// Once now: a page too short to scroll keeps loading.
		check();
		// Captured, so a scroll in any container reaches it.
		const opts = { capture: true, passive: true };
		addEventListener('scroll', check, opts);
		addEventListener('resize', check, opts);
		return () => {
			removeEventListener('scroll', check, opts);
			removeEventListener('resize', check, opts);
		};
	});
</script>

<div class="more" bind:this={el}>
	{#if error}<span class="error" role="alert">{error}</span>{/if}
	<button class="btn btn-sm" type="button" onclick={load} disabled={busy}>{busy ? 'Loading…' : 'Load more'}</button>
</div>

<style>
	.more {
		display: flex;
		justify-content: center;
		align-items: center;
		gap: 10px;
		padding: 16px 0;
		/* Never the scroll anchor: kept in view by the browser as rows are
		   appended, it would load every page in a row. */
		overflow-anchor: none;
	}
</style>
