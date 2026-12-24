import { label } from './format.ts';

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

/** A value of the inventory, in one line. */
export function show(v: unknown): string {
	if (v === null || v === undefined) return '—';
	if (typeof v === 'string') return v;
	if (Array.isArray(v)) return v.length ? v.join(', ') : '—';
	return JSON.stringify(v);
}

/** A change on the timeline of its asset: the values as they were recorded. */
export function diff(c: { before: unknown; after: unknown }): string {
	const exact = (v: unknown) => (v && typeof v === 'object' ? JSON.stringify(v) : show(v));
	if (c.before == null) return exact(c.after);
	return `${exact(c.before)} → ${exact(c.after)}`;
}

/** A change in the feed, where a small object reads as words. */
export function detail(c: { kind: string; before: unknown; after: unknown }): string {
	if (c.kind === 'new_asset') return '';
	const before = words(c.before);
	const after = words(c.after);
	return before ? `${before} → ${after}` : after;
}

function words(v: unknown): string {
	if (v === null || v === undefined) return '';
	if (typeof v !== 'object') return String(v);
	if (Array.isArray(v)) return v.join(', ');
	const entries = Object.entries(v);
	if (entries.length > 3) return JSON.stringify(v);
	return entries.map(([k, x]) => `${k} ${typeof x === 'object' ? JSON.stringify(x) : x}`).join(', ');
}

/** A step of how an asset was found. Its run is shown as a link beside it. */
export function lineageText(entry: Record<string, unknown>): string {
	const { step, run: _, ...rest } = entry;
	const extra = Object.entries(rest)
		.map(([k, v]) => `${k} ${show(v)}`)
		.join(', ');
	return label(String(step ?? 'step')) + (extra ? ` (${extra})` : '');
}
