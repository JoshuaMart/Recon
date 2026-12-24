<script lang="ts">
	import { bytes, count, dueRenders } from '#lib/format.ts';
	import { get } from '#lib/config.ts';
	import type { Health, Settings } from '#lib/types.ts';

	let { health, settings }: { health: Health | null; settings: Settings | null } = $props();

	const verification = $derived(settings ? get(settings.config, 'verification.enabled') : undefined);
	const rows = $derived([
		{ name: 'Database', value: health?.database, icon: 'M4 6a8 3 0 1 0 16 0 8 3 0 1 0-16 0v12a8 3 0 0 0 16 0V6M4 12a8 3 0 0 0 16 0' },
		{ name: 'Scope sync', value: health?.sync, icon: 'M4 10a8.3 8.3 0 0 1 15-3l1 2m0-5v5h-5M20 14a8.3 8.3 0 0 1-15 3l-1-2m0 5v-5h5' },
		{ name: 'Chrome', value: health?.render, icon: 'M5 4h14q2 0 2 2v12q0 2-2 2H5q-2 0-2-2V6q0-2 2-2M3 9h18M7 6.5h.2M10 6.5h.2' },
		{ name: 'CT feed', value: health?.ct, icon: 'M9 9a4 4 0 0 0 0 6m6 0a4 4 0 0 0 0-6M6 6a8 8 0 0 0 0 12m12 0a8 8 0 0 0 0-12M12 12h.1' },
		{
			name: 'Verification', value: verification === undefined ? undefined : verification ? 'on' : 'off',
			icon: 'M12 2l8 3v6q0 7-8 11-8-4-8-11V5zM8.5 12l2.5 2.5 5-5'
		}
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
					<dt>
						<svg width="18" height="18" viewBox="0 0 24 24" fill="none" aria-hidden="true">
							<path d={row.icon} stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round" />
						</svg>
						{row.name}
					</dt>
					<dd>
						{#if row.value}
							<span class="state {tone(row.value)}"><span class="dot" aria-hidden="true"></span>{row.value}</span>
						{:else}
							<span class="muted small">Unavailable</span>
						{/if}
					</dd>
				</div>
			{/each}
		</dl>
	</section>
	<div class="usage panel">
		<section>
			<h3>Render queue</h3>
			{#if health.render_queue}
				<strong class="num">{dueRenders(health.render_queue)}</strong>
				<span class="muted small num">High {health.render_queue.high} · Normal {health.render_queue.normal} · Low {health.render_queue.low}</span>
			{:else}
				<span class="muted small">Unavailable</span>
			{/if}
		</section>
		<section>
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
		padding: clamp(16px, 2.2vw, 26px);
		gap: 12px;
	}
	h3 {
		font-size: 16px;
		letter-spacing: -.02em;
		font-weight: 600;
	}
	dt {
		display: flex;
		align-items: center;
		gap: 12px;
	}
	svg { color: var(--muted); }
	dl, dd {
		margin: 0;
	}
	dl div {
		display: flex;
		justify-content: space-between;
		align-items: center;
		padding: 15px 0;
		gap: 8px;
		color: var(--text-body);
	}
	dl div + div {
		border-top: 1px solid var(--line);
	}
	dl div:last-child {
		padding-bottom: 0;
	}
	.state {
		display: inline-flex;
		align-items: center;
		color: var(--muted);
		font-size: 13px;
		font-weight: 500;
		gap: 9px;
	}
	.state .dot { box-shadow: 0 0 0 4px color-mix(in srgb, currentColor 12%, transparent); }
	.ok { color: var(--accent-text); }
	.bad { color: var(--bad); }
	.info { color: var(--info-text); }
	.usage {
		display: grid;
		grid-template-columns: repeat(2, minmax(0, 1fr));
		margin-top: 18px;
		gap: 0;
	}
	.usage section {
		display: grid;
		align-content: start;
		gap: 8px;
	}
	.usage section + section {
		border-left: 1px solid var(--line);
		padding-left: clamp(16px, 3vw, 36px);
	}
	.usage h3 {
		font-size: 14px;
		font-weight: 500;
		color: var(--text-body);
	}
	@media (max-width: 520px) {
		.usage { gap: 12px; }
		.usage section + section { padding-left: 12px; }
		.usage .small { text-wrap: pretty; }
	}
	strong {
		font-size: 26px;
		font-weight: 600;
		line-height: 1.25;
		letter-spacing: -.025em;
	}
</style>
