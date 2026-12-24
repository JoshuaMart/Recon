import { plural } from './format.ts';

/** The configuration in effect, as /api/settings gives it. */
export type Config = Record<string, any>;

export type Kind = 'text' | 'mono' | 'duration' | 'secret' | 'flag' | 'ports' | 'origins' | 'share';

export interface Setting {
	key: string;
	label: string;
	kind: Kind;
	hint?: string;
}

export interface Group {
	title: string;
	rows: Setting[];
}

/** The config by what it governs, each key with what it means. */
export const groups: Group[] = [
	{
		title: 'Instance',
		rows: [
			{ key: 'public_url', label: 'Public URL', kind: 'mono', hint: 'how runs and the browser reach Recon' },
			{ key: 'http.addr', label: 'Listen address', kind: 'mono' },
			{ key: 'api_key', label: 'API key', kind: 'secret' },
			{ key: 'database.url', label: 'Database', kind: 'secret' },
			{ key: 'log.level', label: 'Log level', kind: 'text' },
			{ key: 'log.format', label: 'Log format', kind: 'text' },
			{ key: 'geoip_dir', label: 'GeoIP files', kind: 'mono', hint: 'ASN and country' }
		]
	},
	{
		title: 'Scope sync',
		rows: [
			{ key: 'scopes_extractor.url', label: 'ScopesExtractor', kind: 'mono' },
			{ key: 'scopes_extractor.api_key', label: 'API key', kind: 'secret' },
			{ key: 'scopes_extractor.interval', label: 'Every', kind: 'duration' },
			{ key: 'scopes_extractor.timeout', label: 'Timeout', kind: 'duration' },
			{ key: 'scopes_extractor.max_removed_ratio', label: 'Refused above', kind: 'text', hint: 'share of programs one pass may archive' }
		]
	},
	{
		title: 'Discovery',
		rows: [
			{ key: 'discovery.auto_scan', label: 'Auto-scan default', kind: 'text', hint: 'for programs that set none' },
			{ key: 'discovery.ports', label: 'Ports', kind: 'ports' },
			{ key: 'fastrecon.url', label: 'FastRecon', kind: 'mono' },
			{ key: 'fastrecon.api_token', label: 'API token', kind: 'secret' },
			{ key: 'fastrecon.slots', label: 'Runs in flight', kind: 'text' },
			{ key: 'fastrecon.timeout', label: 'Run timeout', kind: 'duration' }
		]
	},
	{
		title: 'Runner',
		rows: [
			{ key: 'runner.provider', label: 'Recon and verification on', kind: 'text', hint: 'serve: this stack; scaleway: a Serverless Job per run. CT stays on serve' },
			{ key: 'runner.region', label: 'Region', kind: 'mono' },
			{ key: 'runner.job_id', label: 'Job definition', kind: 'mono' },
			{ key: 'runner.secret_key', label: 'Secret key', kind: 'secret' },
			{ key: 'runner.callback_url', label: 'Callback', kind: 'mono', hint: 'where a job reaches Recon; the public URL when empty' },
			{ key: 'runner.slots', label: 'Jobs at once', kind: 'text' },
			{ key: 'runner.grace', label: 'Report token past the deadline', kind: 'duration' },
			{ key: 'runner.report_timeout', label: 'Report delivery wait', kind: 'duration' },
			{ key: 'runner.endpoint', label: 'API', kind: 'mono' }
		]
	},
	{
		title: 'Verification',
		rows: [
			{ key: 'verification.enabled', label: 'Enabled', kind: 'flag', hint: 'probes every in-scope host on its due date' },
			{ key: 'verification.resolve', label: 'Resolve every', kind: 'duration' },
			{ key: 'verification.full', label: 'Full probe every', kind: 'duration' },
			{ key: 'verification.dormant', label: 'Dormant hosts every', kind: 'duration' },
			{ key: 'verification.archive_after', label: 'Archived after', kind: 'duration' },
			{ key: 'verification.batch', label: 'Hosts per run', kind: 'text' },
			{ key: 'verification.dead_origins', label: 'Dead origins', kind: 'origins' }
		]
	},
	{
		title: 'Renders',
		rows: [
			{ key: 'render.browsers', label: 'Chrome', kind: 'mono' },
			{ key: 'render.concurrency', label: 'Most in flight', kind: 'text' },
			{ key: 'render.periodic', label: 'Again after', kind: 'duration' },
			{ key: 'render.retry', label: 'Retry after', kind: 'duration' },
			{ key: 'render.timeout', label: 'Timeout', kind: 'duration' },
			{ key: 'render.page_timeout', label: 'Page timeout', kind: 'duration' },
			{ key: 'render.user_agent', label: 'User agent', kind: 'mono', hint: 'what targets see of a render' },
			{ key: 'screenshots.dir', label: 'Screenshots', kind: 'mono' },
			{ key: 'screenshots.keep', label: 'Kept per asset', kind: 'text' },
			{ key: 'screenshots.quality', label: 'JPEG quality', kind: 'text' },
			{ key: 'screenshots.disk_threshold', label: 'Disk alert past', kind: 'share', hint: 'of the filesystem in use' }
		]
	},
	{
		title: 'Certificate Transparency',
		rows: [
			{ key: 'ct.url', label: 'Feed', kind: 'mono', hint: 'names under a wildcard are probed at once, verification on or off' },
			{ key: 'ct.max_per_hour', label: 'Per program and hour', kind: 'text', hint: 'names created at most, the rest counted' },
			{ key: 'ct.reload', label: 'Wildcards read every', kind: 'duration' }
		]
	},
	{
		title: 'Notifications',
		rows: [
			{ key: 'notify.discord_url', label: 'Discord webhook', kind: 'secret' },
			{ key: 'notify.webhook_url', label: 'Webhook', kind: 'secret' },
			{ key: 'notify.webhook_header', label: 'Webhook header', kind: 'secret' },
			{ key: 'notify.broken_after', label: 'Broken after', kind: 'duration', hint: 'a component failing this long is announced' }
		]
	}
];

/** The value of a dotted key. */
export const get = (c: Config, key: string) => key.split('.').reduce<any>((o, k) => o?.[k], c);

/** The groups, and what none of them names under Other: a new setting is never hidden. */
export function allGroups(config: Config): Group[] {
	const named = new Set(groups.flatMap((g) => g.rows.map((r) => r.key)));
	const rest = leaves(config).filter((k) => !named.has(k));
	if (!rest.length) return groups;
	return [...groups, { title: 'Other', rows: rest.map((k) => ({ key: k, label: k.split('.').pop()!, kind: kindOf(get(config, k)) })) }];
}

/** A secret comes as {set: bool}, never as its value. */
const isSecret = (v: unknown) => typeof v === 'object' && v !== null && 'set' in v;

/** Every key that holds a value, a secret counting as one. */
function leaves(o: Config, prefix = ''): string[] {
	return Object.entries(o).flatMap(([k, v]) => {
		const key = prefix ? `${prefix}.${k}` : k;
		const nested = v && typeof v === 'object' && !Array.isArray(v) && !isSecret(v);
		return nested ? leaves(v, key) : [key];
	});
}

function kindOf(v: unknown): Kind {
	if (isSecret(v)) return 'secret';
	return typeof v === 'boolean' ? 'flag' : 'mono';
}

/** "504h0m0s" as "21 days": Go prints durations in hours at most. */
export function goDuration(v: string): string {
	const m = /^(?:(\d+)h)?(?:(\d+)m(?!s))?(?:([\d.]+)s)?$/.exec(v);
	if (!m) return v;
	const s = Number(m[1] ?? 0) * 3600 + Number(m[2] ?? 0) * 60 + Number(m[3] ?? 0);
	const unit = (n: number, name: string) => `${n} ${plural(n, name)}`;
	if (s >= 2 * 86400 && s % 86400 === 0) return unit(s / 86400, 'day');
	if (s >= 3600 && s % 3600 === 0) return unit(s / 3600, 'hour');
	if (s >= 60 && s % 60 === 0) return unit(s / 60, 'minute');
	return unit(s, 'second');
}
