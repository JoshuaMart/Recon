<script lang="ts">
	import type { Snippet } from 'svelte';

	// The browser's popover: it closes on Escape or a click outside, gives the
	// focus back, and no scrolling container cuts it.
	let { label, width = 280, class: look = 'btn', trigger, children }: {
		label: string;
		width?: number;
		class?: string;
		trigger: Snippet;
		children: Snippet<[close: () => void]>;
	} = $props();

	const id = $props.id();
	let open = $state(false);
	let x = $state(0);
	let y = $state(0);
	let button: HTMLButtonElement;
	let panel: HTMLDivElement;

	function place() {
		const r = button.getBoundingClientRect();
		x = Math.max(16, Math.min(r.left, innerWidth - width - 16));
		y = r.bottom + 6;
	}

	function onbeforetoggle(e: ToggleEvent) {
		if (e.newState !== 'open') return;
		open = true;
		place();
	}

	/** Only once shown can a field take the focus. Not on a touch screen, whose
	 * keyboard would cover the panel. */
	function ontoggle(e: ToggleEvent) {
		// Not before: emptied while it closes, it would have no focus to give back.
		if (e.newState === 'closed') open = false;
		else if (matchMedia('(hover: hover)').matches) panel.querySelector('input')?.focus();
	}
</script>

<svelte:window onresize={() => open && place()} />

<button type="button" class={look} bind:this={button} popovertarget={id} aria-expanded={open}>{@render trigger()}</button>
<div {id} popover="auto" role="dialog" aria-label={label} bind:this={panel} {onbeforetoggle} {ontoggle}
	style:--x="{x}px" style:--y="{y}px" style:--w="{width}px">
	{#if open}{@render children(() => panel.hidePopover())}{/if}
</div>

<style>
	div {
		position: fixed;
		inset: var(--y) auto auto var(--x);
		width: min(var(--w), calc(100vw - 32px));
		max-height: min(560px, calc(100dvh - var(--y) - 16px));
		margin: 0;
		padding: 6px;
		border: 0;
		border-radius: 12px;
		background: var(--raised);
		color: var(--text);
		box-shadow: var(--shadow);
		overflow-y: auto;
		overscroll-behavior: contain;
		scrollbar-width: thin;
	}
	/* Under the thumb, and above the page. */
	@media (max-width: 720px) {
		div {
			inset: auto 0 0;
			width: 100%;
			max-height: 70dvh;
			padding: 12px 12px 24px;
			border-radius: 16px 16px 0 0;
		}
		div::backdrop { background: oklch(0 0 0 / 0.5); }
	}
</style>
