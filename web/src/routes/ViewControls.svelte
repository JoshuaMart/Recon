<script lang="ts">
	let {
		view,
		layout,
		loading,
		found,
		nav
	}: {
		view: string;
		layout: string;
		loading: boolean;
		/** How many results, empty when the search was refused. */
		found: string;
		nav: (to: { view?: string; layout?: string }) => void;
	} = $props();
</script>

<div class="controls">
	<p class="num count" aria-live="polite">
		{#if loading}Searching…{:else if found}<strong>{found}</strong> {view}{/if}
	</p>
	<div class="right">
	<div role="group" aria-label="View" class="seg-group">
		<button class="seg" type="button" aria-pressed={view === 'services'} onclick={() => nav({ view: 'services' })}>Services</button>
		<button class="seg" type="button" aria-pressed={view === 'hosts'} onclick={() => nav({ view: 'hosts' })}>Hosts</button>
	</div>
	<div role="group" aria-label="Layout" class="seg-group">
		<button class="seg" type="button" aria-pressed={layout === 'list'} aria-label="List" onclick={() => nav({ layout: 'list' })}>
			<svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" aria-hidden="true"
				><path d="M4 6h16M4 12h16M4 18h16" /></svg
			>
		</button>
		<button class="seg" type="button" aria-pressed={layout === 'grid'} aria-label="Screenshot grid" onclick={() => nav({ layout: 'grid' })}>
			<svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true"
				><rect x="4" y="4" width="7" height="7" rx="1" /><rect x="13" y="4" width="7" height="7" rx="1" /><rect x="4" y="13" width="7" height="7" rx="1" /><rect
					x="13"
					y="13"
					width="7"
					height="7"
					rx="1"
				/></svg
			>
		</button>
	</div>
	</div>
</div>

<style>
	.controls,
	.right {
		display: flex;
		gap: 10px;
		align-items: center;
	}
	.controls {
		justify-content: space-between;
	}
	.count {
		margin: 0;
		font-size: 13px;
		color: var(--muted);
	}
	.count strong {
		color: var(--text-strong);
		font-weight: 600;
	}
</style>
