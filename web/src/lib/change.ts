import { day, label } from './format.ts';
import type { Change } from './types.ts';

/** The kinds the feed filters on. */
export const changeKinds = [
	'new_asset',
	'lifecycle_changed',
	'scope_changed',
	'dns_changed',
	'port_opened',
	'port_closed',
	'http_changed',
	'tech_added',
	'tech_removed',
	'tech_version_changed',
	'render_changed'
];

/** The badge tone of a kind, where it says something. */
export const kindTone: Record<string, string> = {
	new_asset: 'info',
	lifecycle_changed: 'warn',
	scope_changed: 'warn',
	port_opened: 'ok',
	tech_added: 'ok',
	tech_version_changed: 'info'
};

/** A value of the inventory, in one line. */
export function show(v: unknown): string {
	if (v === null || v === undefined) return '—';
	if (typeof v === 'string') return v;
	if (Array.isArray(v)) return v.length ? v.join(', ') : '—';
	return JSON.stringify(v);
}

/** One thing that moved in a change: a value for another, or what left a list
 * and what entered it. */
export interface Part {
	name: string;
	from?: string;
	to?: string;
	gone?: string[];
	came?: string[];
}

type Values = Record<string, unknown>;
const isObject = (v: unknown): v is Values => typeof v === 'object' && v !== null && !Array.isArray(v);

/** What moved in a change, and only that: an observation is recorded whole. */
export function parts(c: { kind: string; before: unknown; after: unknown }): Part[] {
	if (c.kind === 'new_asset') return [];
	const before = isObject(c.before) ? c.before : {};
	const after = isObject(c.after) ? c.after : {};
	if (c.kind.startsWith('tech_')) {
		return [{ name: show(after.name ?? before.name), from: text(before.version), to: text(after.version) }];
	}
	// One value each, which the kind of the change already names.
	if (/^(port|lifecycle|scope)_/.test(c.kind)) {
		return [{ name: '', from: text(Object.values(before)[0]), to: text(Object.values(after)[0]) }];
	}
	return moved(before, after);
}

/** Before the rest of a change is a number. */
export const mostParts = 4;
export const mostValues = 3;
// About what a line of the timeline holds.
const lineLength = 100;

/** Whether a value for another is too long to read on one line. */
export const isLong = (p: Part) => (p.from?.length ?? 0) + (p.to?.length ?? 0) > lineLength;

/** Whether the short form of a change leaves something out. */
export function isCut(ps: Part[]): boolean {
	const cut = (list: string[] = []) => list.length > mostValues || list.join(', ').length > lineLength;
	return ps.length > mostParts || ps.some((p) => isLong(p) || cut(p.gone) || cut(p.came));
}

// What says the most of a change, first: the database gives keys in an order of
// its own, and only the first parts are shown.
const telling = ['status_code', 'title', 'final_url', 'external_redirect', 'chain', 'url', 'server', 'addresses', 'cname'];
// A certificate renewed on its date, and headers, come after the rest.
const least = ['tls', 'headers'];
const rank = (key: string) => (telling.includes(key) ? telling.indexOf(key) : telling.length + least.indexOf(key) + 1);

function moved(before: Values, after: Values): Part[] {
	const out: Part[] = [];
	const keys = [...new Set([...Object.keys(before), ...Object.keys(after)])];
	for (const key of keys.sort((a, b) => rank(a) - rank(b))) {
		const [b, a] = [before[key], after[key]];
		// The technologies of a page have changes of their own.
		if (key === 'technologies' || JSON.stringify(b) === JSON.stringify(a)) continue;
		if (key === 'chain') out.push(...hops(b, a));
		else if (Array.isArray(b ?? a) && Array.isArray(a ?? b)) out.push(list(label(key), (b ?? []) as unknown[], (a ?? []) as unknown[]));
		else if (isObject(b ?? a) && isObject(a ?? b)) out.push(...moved((b ?? {}) as Values, (a ?? {}) as Values));
		else out.push({ name: label(key), from: text(b), to: text(a) });
	}
	return out;
}

/** The pages a browser went through. The last one is the page seen. */
function hops(b: unknown, a: unknown): Part[] {
	const [was, is] = [b, a].map((v) => (Array.isArray(v) ? v : []) as Values[]);
	const page = moved(was.at(-1) ?? {}, is.at(-1) ?? {});
	const through = (chain: Values[]) => chain.slice(0, -1).map((h) => h.url);
	const [from, to] = [through(was), through(is)];
	return JSON.stringify(from) === JSON.stringify(to) ? page : [...page, list('redirects', from, to)];
}

function list(name: string, b: unknown[], a: unknown[]): Part {
	const key = (v: unknown) => JSON.stringify(v);
	const [was, is] = [new Set(b.map(key)), new Set(a.map(key))];
	const gone = b.filter((v) => !is.has(key(v))).map(entry);
	const came = a.filter((v) => !was.has(key(v))).map(entry);
	// The same values in another order: a chain, where the order says something.
	if (!gone.length && !came.length) return { name, from: b.map(entry).join(', '), to: a.map(entry).join(', ') };
	// Named the same on both sides, it is there still, with another content.
	return {
		name,
		gone: gone.filter((v) => !came.includes(v)),
		came: came.map((v) => (gone.includes(v) ? `${v} (changed)` : v))
	};
}

const entry = (v: unknown) => (isObject(v) ? show(v.url ?? v.name ?? v) : show(v));
const text = (v: unknown) => (v === null || v === undefined || v === '' ? undefined : show(v));

/** Changes in a row on one asset, the same day. */
export interface Moves {
	first: Change;
	unseen: boolean;
	changes: Change[];
}

/** The feed as days, and in each the assets that moved. */
export function byDay(changes: Change[], now = Date.now()): { day: string; assets: Moves[] }[] {
	const out: { day: string; assets: Moves[] }[] = [];
	for (const c of changes) {
		const name = day(c.at, now);
		if (out.at(-1)?.day !== name) out.push({ day: name, assets: [] });
		const { assets } = out.at(-1)!;
		if (assets.at(-1)?.first.asset_id !== c.asset_id) assets.push({ first: c, unseen: false, changes: [] });
		const last = assets.at(-1)!;
		last.changes.push(c);
		last.unseen ||= !!c.unseen;
	}
	return out;
}

/** A step of how an asset was found. Its run is shown as a link beside it. */
export function lineageText(entry: Record<string, unknown>): string {
	const { step, run: _, ...rest } = entry;
	const extra = Object.entries(rest)
		.map(([k, v]) => `${k} ${show(v)}`)
		.join(', ');
	return label(String(step ?? 'step')) + (extra ? ` (${extra})` : '');
}
