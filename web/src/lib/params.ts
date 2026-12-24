import { goto } from '$app/navigation';
import { page } from '$app/state';

/** A filter kept in the address, so that coming back to the list finds it
 * again. One that is not among the known values is the first of them. */
export function param(name: string, known?: readonly string[]): string {
	const v = page.url.searchParams.get(name) ?? '';
	return known && !known.includes(v) ? known[0] : v;
}

/** Changes filters in place: a filter is not a page to go back to. */
export function setParams(to: Record<string, string>) {
	const u = new URLSearchParams(page.url.searchParams.toString());
	for (const [k, v] of Object.entries(to)) {
		if (v) u.set(k, v);
		else u.delete(k);
	}
	const s = u.toString();
	goto(page.url.pathname + (s ? '?' + s : ''), { replace: true, reset: false });
}
