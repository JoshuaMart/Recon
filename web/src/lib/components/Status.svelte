<script lang="ts">
	import { statusTone } from '#lib/format.ts';

	// The probe's status is given where the browser's is the one shown.
	let { code, probe = null }: { code: number | null; probe?: number | null } = $props();
</script>

{#if code !== null}
	<span class="badge num mono {statusTone(code)}">{code}</span>
	{#if probe !== null && probe !== code}
		<span class="probe" title="The browser got {code}, the probe {probe}">probe {probe}</span>
	{/if}
{/if}

<style>
	.probe {
		font-size: 12px;
		color: var(--muted);
		white-space: nowrap;
	}
</style>
