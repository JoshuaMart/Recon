<script lang="ts">
	import { afterNavigate } from '$app/navigation';
	import type { Snippet } from 'svelte';

	let { id, label, title, badge = '', badgeLabel = '', children }: {
		id: string;
		label: string;
		title?: string;
		/** What the closed menu hides and must still say, and how it reads aloud. */
		badge?: string;
		badgeLabel?: string;
		children: Snippet;
	} = $props();

	let open = $state(false);
	let root: HTMLElement;
	let trigger: HTMLButtonElement;

	afterNavigate(() => (open = false));

	function outside(event: Event) {
		if (open && !root.contains(event.target as Node)) open = false;
	}

	function escape(event: KeyboardEvent) {
		if (open && event.key === 'Escape') {
			open = false;
			trigger.focus();
		}
	}
</script>

<svelte:window onpointerdown={outside} onfocusin={outside} onkeydown={escape} />

<nav bind:this={root} aria-label={label} class:local={title !== undefined}>
	<button type="button" bind:this={trigger} aria-controls={id} aria-expanded={open}
		aria-label={title ? label + ' section, ' + title : label + ' navigation' + (badge ? ', ' + badgeLabel : '')}
		onclick={() => (open = !open)}>
		{#if title}
			{title}
			<svg viewBox="0 0 20 20" aria-hidden="true"><path d="M5 8l5 5 5-5" /></svg>
		{:else}
			<svg viewBox="0 0 20 20" aria-hidden="true">
				<path d={open ? 'M4 4l12 12M4 16L16 4' : 'M2 5h16M2 10h16M2 15h16'} />
			</svg>
			{#if badge && !open}<span class="badge info num" aria-hidden="true">{badge}</span>{/if}
		{/if}
	</button>
	<div {id} class:open>{@render children()}</div>
</nav>

<style>
	nav { position: relative; }
	div {
		display: flex;
		gap: 2px;
		flex-wrap: wrap;
	}
	.local div {
		flex-direction: column;
		gap: 4px;
	}
	button {
		display: none;
		justify-content: center;
		align-items: center;
		gap: 6px;
		cursor: pointer;
		font: inherit;
		font-weight: 550;
		background: none;
		color: var(--text-strong);
		border: 0;
		border-radius: 8px;
		min-width: 44px;
		height: 44px;
		padding: 0 12px;
	}
	button[aria-expanded='true'] { color: var(--accent-text); }
	.badge {
		padding: 0 6px;
		border-radius: 999px;
		font-size: 11px;
		font-weight: 600;
	}
	@media (hover: hover) {
		button:hover { color: var(--accent-text); }
	}
	svg {
		width: 20px;
		height: 20px;
		stroke: currentColor;
		stroke-width: 1.6;
		stroke-linecap: round;
		fill: none;
	}
	.local button { padding: 0; }
	.local svg { color: var(--muted); }
	@media (max-width: 980px) {
		nav:not(.local) { position: static; }
		nav:not(.local) div { left: 16px; }
		.local { margin-bottom: 14px; }
		button { display: inline-flex; }
		div {
			display: none;
			position: absolute;
			z-index: 45;
			top: calc(100% + 4px);
			left: 0;
			width: min(270px, calc(100vw - 32px));
			max-height: min(60dvh, 360px);
			overflow-y: auto;
			background: var(--raised);
			border-radius: 12px;
			padding: 6px;
			box-shadow: var(--shadow);
		}
		div.open {
			display: flex;
			flex-direction: column;
			flex-wrap: nowrap;
		}
		div :global(a) {
			flex: none;
			min-height: 44px;
		}
	}
</style>
