<script lang="ts">
	import { bytes, count, dueRenders } from '#lib/format.ts';
	import { get } from '#lib/config.ts';
	import type { Health, Settings } from '#lib/types.ts';

	let { health, settings }: { health: Health | null; settings: Settings | null } = $props();

	const verification = $derived(settings ? get(settings.config, 'verification.enabled') : undefined);
	const rows = $derived([
		{ name: 'Database', value: health?.database },
		{ name: 'Scope sync', value: health?.sync },
		{ name: 'Chrome', value: health?.render },
		{ name: 'CT feed', value: health?.ct },
		{ name: 'Verification', value: verification === undefined ? undefined : verification ? 'on' : 'off' }
	]);

	function tone(value: string) {
		if (['ok', 'connected', 'on'].includes(value)) return 'ok';
		if (['failing', 'unreachable', 'degraded', 'disconnected'].includes(value)) return 'bad';
		return value === 'pending' ? 'info' : '';
	}
</script>

{#if !health}
	<p class="muted" role="status">Loading status…</p>
{:else}
	{#if health.status === 'unreachable'}
		<p class="error" role="alert">Service status unavailable. Retrying in 30 seconds.</p>
	{/if}
	<section class="panel" aria-label="Service status">
		<h3>Service status</h3>
		<dl>
			{#each rows as row (row.name)}
				<div>
					<dt>{row.name}</dt>
					<dd>
						{#if row.value}
							<span class="badge {tone(row.value)}"><span class="dot" aria-hidden="true"></span>{row.value}</span>
						{:else}
							<span class="muted small">Unavailable</span>
						{/if}
					</dd>
				</div>
			{/each}
		</dl>
	</section>
	<div class="usage">
		<section class="panel">
			<h3>Render queue</h3>
			{#if health.render_queue}
				<strong class="num">{dueRenders(health.render_queue)}</strong>
				<span class="muted small num">High {health.render_queue.high} · Normal {health.render_queue.normal} · Low {health.render_queue.low}</span>
			{:else}
				<span class="muted small">Unavailable</span>
			{/if}
		</section>
		<section class="panel">
			<h3>Screenshots</h3>
			{#if settings}
				<strong class="num">{bytes(settings.screenshots.bytes)}</strong>
				<span class="muted small num">{count(settings.screenshots.count)} distinct, excluding thumbnails</span>
			{:else}
				<span class="muted small">Unavailable</span>
			{/if}
		</section>
	</div>
{/if}

<style>
	.panel {
		padding: 20px;
		gap: 8px;
	}
	h3 {
		font-size: 15px;
		font-weight: 600;
	}
	dl, dd {
		margin: 0;
	}
	dl div {
		display: flex;
		justify-content: space-between;
		align-items: center;
		padding: 12px 0;
		gap: 8px;
		color: var(--text-body);
	}
	dl div + div {
		border-top: 1px solid var(--line);
	}
	dl div:last-child {
		padding-bottom: 0;
	}
	.badge {
		gap: 7px;
		padding: 3px 9px;
	}
	.usage {
		display: grid;
		grid-template-columns: repeat(auto-fit, minmax(min(100%, 240px), 1fr));
		gap: 16px;
		margin-top: 16px;
	}
	strong {
		font-size: 26px;
		font-weight: 600;
		line-height: 1.25;
		letter-spacing: -.025em;
	}
</style>
