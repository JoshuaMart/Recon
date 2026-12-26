/** A query string from the set values only. */
export function qs(params: Record<string, string | number | undefined | null>): string {
	const u = new URLSearchParams();
	for (const [k, v] of Object.entries(params)) if (v !== undefined && v !== null && v !== '') u.set(k, String(v));
	const s = u.toString();
	return s ? '?' + s : '';
}

/** The search screen on a query. The default view and layout stay out of the address. */
export const searchURL = (q: string, view = 'services', layout = 'list') =>
	'/' + qs({ q, view: view === 'services' ? '' : view, layout: layout === 'list' ? '' : layout });

export const shotURL = (key: string) => '/api/screenshots/' + key;

/** An export of a search, or its count. */
export const exportURL = (params: { q: string; view: string; format?: string; omit?: string }, path = '') =>
	'/api/search/export' + path + qs(params);
