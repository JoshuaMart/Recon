<script lang="ts">
	import { onMount } from 'svelte';
	import { api } from '#lib/api.ts';
	import { ago, dateTime, plural } from '#lib/format.ts';
	import type { Notification } from '#lib/types.ts';

	let notifications = $state<Notification[]>([]);
	let channels = $state<string[]>([]);

	async function load() {
		const r = await api.get<{ notifications: Notification[]; channels: string[] }>('/api/notifications');
		notifications = r.notifications;
		channels = r.channels;
	}

	onMount(() => {
		load();
		const t = setInterval(load, 30_000);
		return () => clearInterval(t);
	});

	function title(n: Notification): string {
		if (n.kind === 'saved_search') return `Saved search “${n.title}”: ${n.total} new ${n.total === 1 ? 'match' : 'matches'}`;
		if (n.kind === 'ct_live') return `${n.title}: ${n.total} ${plural(n.total, 'service')} live on names from certificates`;
		return n.title;
	}

	const outcomes: Record<string, [text: string, tone: string]> = {
		sent: ['sent', 'ok'],
		failed: ['failed', 'bad'],
		no_channel: ['not sent', '']
	};

	/** What became of it, and its tone. Without an outcome, it is still to send. */
	function outcome(n: Notification): [text: string, tone: string] {
		return outcomes[n.outcome ?? ''] ?? [n.attempts ? 'retrying' : 'waiting', 'info'];
	}
</script>

<section class="panel" aria-label="Notifications">
	<div class="panel-head">
		<h2>Notifications</h2>
		<span class="muted small">
			{channels.length ? 'Sent to ' + channels.join(' and ') : 'No channel set: kept here only'}
		</span>
	</div>
	{#if notifications.length}
		<ul class="notes">
			{#each notifications as n (n.id)}
				{@const [text, tone] = outcome(n)}
				<li>
					<time class="muted num" datetime={n.created_at} title={dateTime(n.created_at)}>{ago(n.created_at)}</time>
					<div class="what">
						<span>{title(n)}</span>
						{#if n.items.length}
							<span class="mono muted q">{n.items.slice(0, 3).join(' · ')}{n.total > 3 ? ` · and ${n.total - 3} more` : ''}</span>
						{/if}
						{#if n.last_error}<span class="err small">{n.last_error}</span>{/if}
					</div>
					<span class="badge {tone}">{text}</span>
					{#if n.link}<a class="small" href={n.link.replace(/^https?:\/\/[^/]+/, '')}>Open</a>{/if}
				</li>
			{/each}
		</ul>
	{:else}
		<p class="muted small">None yet. A recon that ends, an alerting saved search with new matches or a component failing for a while sends one.</p>
	{/if}
</section>

<style>
	.panel-head {
		display: flex;
		justify-content: space-between;
		align-items: baseline;
		gap: 12px;
		flex-wrap: wrap;
	}
	.panel-head h2 {
		font-size: 11px;
		font-weight: 600;
		letter-spacing: 0.05em;
		text-transform: uppercase;
		color: var(--faint);
	}
	.notes {
		list-style: none;
		margin: 0;
		padding: 0;
		display: flex;
		flex-direction: column;
	}
	.notes li {
		display: flex;
		gap: 12px;
		align-items: center;
		padding: 9px 0;
		border-top: 1px solid var(--line-soft);
		font-size: 13px;
	}
	.notes li:first-child {
		border-top: 0;
		padding-top: 0;
	}
	.notes time {
		flex: 0 0 110px;
		font-size: 12px;
	}
	.err {
		color: oklch(0.8 0.1 25);
	}
	.what {
		flex: 1 1 280px;
		min-width: 0;
		display: flex;
		flex-direction: column;
		gap: 2px;
	}
	.q {
		font-size: 12px;
		overflow: hidden;
		text-overflow: ellipsis;
		white-space: nowrap;
	}
</style>
