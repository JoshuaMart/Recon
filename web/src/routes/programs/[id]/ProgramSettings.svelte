<script lang="ts">
	import { capitalize, label } from '#lib/format.ts';
	import type { Program } from '#lib/types.ts';

	let {
		program,
		save
	}: {
		program: Pick<Program, 'state' | 'auto_scan' | 'effective_auto_scan'>;
		/** Whether the edit was stored. */
		save: (edit: Partial<Pick<Program, 'state' | 'auto_scan'>>) => Promise<boolean>;
	} = $props();

	const autoScan = $derived(program.auto_scan ?? 'inherit');

	async function setAutoScan(select: HTMLSelectElement) {
		// Refused, the list goes back to what is stored.
		if (!(await save({ auto_scan: select.value === 'inherit' ? null : select.value }))) select.value = autoScan;
	}
</script>

<section class="panel settings" aria-label="Settings">
	<div class="setting">
		<span class="label">State</span>
		<div role="group" aria-label="State" class="seg-group">
			{#each ['active', 'paused', 'archived'] as s (s)}
				<button class="seg" type="button" aria-pressed={program.state === s} onclick={() => save({ state: s })}>{capitalize(s)}</button>
			{/each}
		</div>
	</div>
	<div class="setting">
		<label class="label" for="auto">Auto-scan of new wildcards</label>
		<select id="auto" class="select" value={autoScan} onchange={(e) => setAutoScan(e.currentTarget)}>
			<option value="inherit">Global default{program.auto_scan ? '' : ` (${label(program.effective_auto_scan)})`}</option>
			<option value="off">Off</option>
			<option value="on_new">On new</option>
		</select>
	</div>
	<p class="muted small">Paused and archived programs get no probes and no renders. Nothing is deleted.</p>
</section>

<style>
	.settings {
		flex-direction: row;
		flex-wrap: wrap;
		gap: 16px 32px;
		align-items: flex-end;
	}
	.setting {
		display: flex;
		flex-direction: column;
		gap: 6px;
	}
</style>
