import { plural } from './format.ts';

/** A configuration, as /api/settings gives it. */
export type Config = Record<string, any>;

/** The configuration in effect, what it would be with nothing set, and the last place that set each key. */
export interface Values {
	config: Config;
	defaults: Config;
	sources: Record<string, string>;
}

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
			{ key: 'scopes_extractor.interval', label: 'Sync every', kind: 'duration' },
			{ key: 'scopes_extractor.timeout', label: 'Sync timeout', kind: 'duration' },
			{ key: 'scopes_extractor.max_removed_ratio', label: 'Most programs archived per sync', kind: 'share', hint: 'a sync archiving more of the active ones is refused' }
		]
	},
	{
		title: 'Discovery',
		rows: [
			{ key: 'discovery.auto_scan', label: 'Auto-scan default', kind: 'text', hint: 'for programs that set none' },
			{ key: 'discovery.ports', label: 'Ports', kind: 'ports' },
			{ key: 'discovery.first_ports', label: 'Ports tried first', kind: 'ports', hint: 'with the known ports of the hosts, the others only where one answers' },
			{ key: 'fastrecon.url', label: 'FastRecon', kind: 'mono' },
			{ key: 'fastrecon.api_token', label: 'API token', kind: 'secret' },
			{ key: 'fastrecon.slots', label: 'Max runs at once', kind: 'text' },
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
			{ key: 'runner.slots', label: 'Max jobs at once', kind: 'text' },
			{ key: 'runner.grace', label: 'Report token past the deadline', kind: 'duration' },
			{ key: 'runner.report_timeout', label: 'Report delivery wait', kind: 'duration' },
			{ key: 'runner.endpoint', label: 'Scaleway API', kind: 'mono' }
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
			{ key: 'verification.dead_origins', label: 'Dead origins', kind: 'origins', hint: 'the pages a CDN serves when the origin is gone' }
		]
	},
	{
		title: 'Renders and screenshots',
		rows: [
			{ key: 'render.browsers', label: 'Chrome', kind: 'mono' },
			{ key: 'render.concurrency', label: 'Max renders at once', kind: 'text' },
			{ key: 'render.periodic', label: 'Render again after', kind: 'duration', hint: 'when the last one succeeded' },
			{ key: 'render.retry', label: 'Retry after', kind: 'duration', hint: 'when the target did not answer' },
			{ key: 'render.timeout', label: 'Render timeout', kind: 'duration' },
			{ key: 'render.page_timeout', label: 'Page timeout', kind: 'duration' },
			{ key: 'render.user_agent', label: 'User agent', kind: 'mono', hint: 'what targets see of a render' },
			{ key: 'screenshots.dir', label: 'Screenshots folder', kind: 'mono' },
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

/** The same as it is written in the configuration: "504h", which "21 days" is not. */
export const shortDuration = (v: string) => v.replace(/m0s$/, 'm').replace(/h0m$/, 'h');

/** The environment variable that sets a key. */
export const variable = (key: string) => 'RECON_' + key.toUpperCase().replaceAll('.', '__');

/** Whether no variable can set a key: one holds a list of texts at most. */
export const fileOnly = (v: Values, key: string) =>
	[get(v.defaults, key), get(v.config, key)].some((l) => Array.isArray(l) && l.some((x) => typeof x !== 'string'));

export const isChanged = (v: Values, key: string) =>
	JSON.stringify(get(v.config, key)) !== JSON.stringify(get(v.defaults, key));

export interface Origin {
	name: string;
	server?: string;
	title?: string;
	statuses?: number[];
}

/** What tells a dead origin from a live one. */
export const signature = (o: Origin) =>
	[o.server && `server ${o.server}`, o.title && `title ${o.title}`, o.statuses?.length && o.statuses.join(', ')].filter(Boolean).join(' · ');

const isEmpty = (v: unknown) => v === '' || v === null || v === undefined || (Array.isArray(v) && !v.length);

/** A value as text. */
export function show(kind: Kind, v: any): string {
	if (kind === 'secret') return v?.set ? 'set' : 'not set';
	if (kind === 'flag') return v ? 'on' : 'off';
	if (isEmpty(v)) return 'not set';
	if (kind === 'share') return `${Math.round(Number(v) * 1000) / 10}%`;
	if (kind === 'duration') return goDuration(String(v));
	if (kind === 'ports') return `${v.length} ${plural(v.length, 'port')}`;
	if (kind === 'origins') return v.map((o: Origin) => `${o.name} (${signature(o)})`).join(', ');
	if (Array.isArray(v) && v.every((x) => typeof x !== 'object')) return v.join(', ');
	return typeof v === 'object' ? JSON.stringify(v) : String(v);
}

/** What to write for a value that show words otherwise, or nothing. */
export function written(kind: Kind, v: any): string {
	if (isEmpty(v)) return '';
	return kind === 'duration' ? shortDuration(String(v)) : kind === 'share' ? String(v) : '';
}

/** What a changed setting was by default, nothing when it was not set. Two lists of ports are told apart by what moved. */
export function showDefault(v: Values, { key, kind }: Setting): string {
	const now = get(v.config, key), before = get(v.defaults, key);
	if (isEmpty(before)) return '';
	if (kind !== 'ports') return show(kind, before);
	const added = now.filter((p: number) => !before.includes(p)), removed = before.filter((p: number) => !now.includes(p));
	// A list that was replaced shares little with the default: past a few, their number says enough.
	const moved = (verb: string, ports: number[]) => ports.length && `${ports.length > 8 ? ports.length : ports.join(' ')} ${verb}`;
	return [show(kind, before), moved('added', added), moved('removed', removed)].filter(Boolean).join(', ');
}

/** The settings that hold every word of a text, in their names, their hint, their value or their group. */
export function find(all: Group[], v: Values, text: string, changedOnly = false): Group[] {
	const words = text.toLowerCase().split(/\s+/).filter(Boolean);
	return all.flatMap((g) => {
		const rows = g.rows.filter((r) => {
			if (changedOnly && !isChanged(v, r.key)) return false;
			const held = [g.title, r.label, r.key, variable(r.key), r.hint, show(r.kind, get(v.config, r.key))].join(' ').toLowerCase();
			return words.every((w) => held.includes(w));
		});
		return rows.length ? [{ ...g, rows }] : [];
	});
}

/** A key or an address in pieces a line may end after, rather than in the middle of a word or of a version. */
export const pieces = (s: string) => s.split(/(?<=[._/])(?![._/\d])/);
