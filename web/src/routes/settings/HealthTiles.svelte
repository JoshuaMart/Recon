<script lang="ts">
	import { bytes, count, dueRenders } from '#lib/format.ts';
	import { get } from '#lib/config.ts';
	import type { Health, Settings } from '#lib/types.ts';

	let { health, settings }: { health: Health | null; settings: Settings | null } = $props();

	function tone(v: string | undefined): string {
		if (v === 'ok') return 'ok';
		if (v === 'failing' || v === 'unreachable' || v === 'degraded') return 'bad';
		if (v === 'pending') return 'info';
		return '';
	}
</script>

<section aria-label="Health" class="tiles">
	{#if health}
		{@const verification = settings ? get(settings.config, 'verification.enabled') : undefined}
		<div class="tile">
			<span class="label">Database</span>
			<span class="state {tone(health.database)}"><span class="dot" aria-hidden="true"></span>{health.database}</span>
		</div>
		<div class="tile">
			<span class="label">Scope sync</span>
			<span class="state {tone(health.sync)}"><span class="dot" aria-hidden="true"></span>{health.sync ?? '—'}</span>
		</div>
		<div class="tile">
			<span class="label">Fingerprinter</span>
			<span class="state {tone(health.render)}"><span class="dot" aria-hidden="true"></span>{health.render ?? '—'}</span>
		</div>
		<div class="tile">
			<span class="label">CT feed</span>
			<span class="state {health.ct === 'disconnected' ? 'bad' : tone(health.ct)}"><span class="dot" aria-hidden="true"></span>{health.ct ?? '—'}</span>
		</div>
		<div class="tile">
			<span class="label">Verification</span>
			<span class="state {verification ? 'ok' : ''}"><span class="dot" aria-hidden="true"></span>{verification === undefined ? '—' : verification ? 'on' : 'off'}</span>
		</div>
		<div class="tile">
			<span class="label">Render queue</span>
			<span class="big num">{health.render_queue ? dueRenders(health.render_queue) : '—'}</span>
			{#if health.render_queue}
				<span class="sub num">high {health.render_queue.high} · normal {health.render_queue.normal} · low {health.render_queue.low}</span>
			{/if}
		</div>
		<div class="tile">
			<span class="label">Screenshots</span>
			<span class="big num">{settings ? bytes(settings.screenshots.bytes) : '—'}</span>
			{#if settings}<span class="sub num">{count(settings.screenshots.count)} distinct, thumbnails not counted</span>{/if}
		</div>
	{/if}
</section>

<style>
	.tiles {
		display: grid;
		grid-template-columns: repeat(auto-fill, minmax(190px, 1fr));
		gap: 12px;
	}
	.tile {
		display: flex;
		flex-direction: column;
		gap: 6px;
		padding: 14px 16px;
		border-radius: 12px;
		background: var(--surface);
		box-shadow: 0 0 0 1px oklch(1 0 0 / 0.06);
		min-width: 0;
	}
	.state {
		display: inline-flex;
		align-items: center;
		gap: 8px;
		font-size: 15px;
		font-weight: 500;
		color: var(--text-body);
	}
	.state .dot {
		width: 8px;
		height: 8px;
		color: var(--faint);
	}
	.state.ok .dot {
		color: var(--accent);
	}
	.state.bad {
		color: oklch(0.85 0.1 25);
	}
	.state.bad .dot {
		color: var(--bad);
	}
	.state.info .dot {
		color: var(--info);
	}
	.big {
		font-size: 22px;
		font-weight: 600;
		line-height: 1.1;
		color: var(--text-strong);
	}
	.sub {
		font-size: 12px;
		color: var(--faint);
	}
</style>
