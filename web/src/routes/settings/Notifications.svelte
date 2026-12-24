<script lang="ts">
	import { onMount } from 'svelte';
	import { api, message } from '#lib/api.ts';
	import { ago, dateTime, plural } from '#lib/format.ts';
	import type { Notification } from '#lib/types.ts';

	let notifications = $state<Notification[] | null>(null);
	let channels = $state<string[]>([]);
	let error = $state('');

	async function load() {
		try {
			const r = await api.get<{ notifications: Notification[]; channels: string[] }>('/api/notifications');
			notifications = r.notifications;
			channels = r.channels;
			error = '';
		} catch (e) {
			error = message(e);
		}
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
	{#if error}<p class="error small" role="alert">{error} Retrying automatically.</p>{/if}
	{#if notifications}
		<span class="muted small">
			{channels.length ? 'Sent to ' + channels.join(' and ') : 'No channel configured. Messages appear here only.'}
		</span>
	{:else if !error}
		<span class="muted small" role="status">Loading notifications…</span>
	{/if}
	{#if notifications?.length}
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
	{:else if notifications && !error}
		<p class="muted small">No notifications yet.</p>
	{/if}
</section>

<style>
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
		overflow-wrap: anywhere;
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
	@media (max-width: 620px) {
		.notes li {
			flex-wrap: wrap;
			gap: 8px;
		}
		.notes time { flex: 1; }
		.what {
			order: -1;
			flex-basis: 100%;
		}
	}
</style>
