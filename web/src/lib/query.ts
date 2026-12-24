/** The query cut on the spaces outside quotes, parentheses and expressions,
 * a NOT kept with what it negates. */
function pieces(q: string): string[] {
	const out: string[] = [];
	let cur = '';
	let depth = 0;
	/** What closes the literal being read: a quote, or the slash of an expression. */
	let close = '';
	for (let i = 0; i < q.length; i++) {
		const ch = q[i];
		if (close) {
			cur += ch;
			if (ch === '\\' && i + 1 < q.length) cur += q[++i];
			else if (ch === close) close = '';
			continue;
		}
		if (ch === '"') close = '"';
		else if (ch === '/' && /[:,]$/.test(cur)) close = '/';
		else if (ch === '(') depth++;
		else if (ch === ')') depth = Math.max(0, depth - 1);
		else if (depth === 0 && /\s/.test(ch)) {
			if (cur.trim() === 'NOT') cur = 'NOT ';
			else {
				if (cur) out.push(cur);
				cur = '';
			}
			continue;
		}
		cur += ch;
	}
	if (cur.trim()) out.push(cur.trim());
	return out;
}

/** The top-level terms of a query: all of them must match. One with an OR at
 * the top has none to take apart, and is a single piece. */
export function terms(q: string): string[] {
	const ps = pieces(q);
	return ps.includes('OR') ? [q.trim()] : ps;
}

/** Whether a piece is one term or group, and not alternatives. */
export const isTerm = (piece: string) => !pieces(piece).includes('OR');

/** The query with term added, or removed when it is already there. */
export function toggle(q: string, term: string): string {
	const ts = terms(q);
	const i = ts.indexOf(term);
	if (i >= 0) {
		ts.splice(i, 1);
		return ts.join(' ');
	}
	// Side by side binds tighter than OR: bare, the term would only narrow the
	// last alternative.
	return [...ts.map((t) => (isTerm(t) ? t : `(${t})`)), term].join(' ');
}

export function without(q: string, index: number): string {
	const ts = terms(q);
	ts.splice(index, 1);
	return ts.join(' ');
}

/** The query with a refused field replaced by the one the server suggests. A
 * name refused by has: comes as "has:name", and its suggestion bare. */
export function correct(q: string, field: string, suggest: string): string {
	if (field.startsWith('has:')) return q.replaceAll(field, 'has:' + suggest);
	return q.replaceAll(field + ':', suggest + ':');
}

/** A literal as the language prints it, quoted when bare it would end early
 * or read as something else. The same rule as the Go printer. */
export function quote(s: string): string {
	if (s === '' || /[\s,()"@]/.test(s) || s.includes('..') || /^[<>/]/.test(s)) {
		return '"' + s.replace(/\\/g, '\\\\').replace(/"/g, '\\"') + '"';
	}
	return s;
}

/** What a filter holds in a query: the values kept, any of which matches, and
 * the values left out. */
export interface Picked {
	include: string[];
	exclude: string[];
}

/** The values of a piece that only lists plain ones for this field. Null for
 * another field, and for what a filter cannot show: a comparison, a range, an
 * expression, a version. */
function plain(piece: string, field: string): { not: boolean; values: string[] } | null {
	const head = piece.match(/^(-|NOT\s+)?(\w+):/);
	if (!head || head[2].toLowerCase() !== field) return null;
	const values: string[] = [];
	const value = /(?:"((?:\\[^]|[^"\\])*)"|([^\s,()"@<>/][^\s,()"@]*))(,|$)/y;
	value.lastIndex = head[0].length;
	for (;;) {
		const m = value.exec(piece);
		if (!m || m[2]?.includes('..')) return null;
		values.push(m[1] === undefined ? m[2] : m[1].replace(/\\([^])/g, '$1'));
		if (!m[3]) return { not: !!head[1], values };
	}
}

/** The pieces a filter stands for, and what they hold. Of two kept lists on one
 * field, which must both match, it takes the first: the other stays a term. */
function held(ps: string[], field: string): Picked & { at: Set<number> } {
	const out = { include: [] as string[], exclude: [] as string[], at: new Set<number>() };
	ps.forEach((piece, i) => {
		const t = plain(piece, field);
		if (!t || (!t.not && out.include.length)) return;
		out[t.not ? 'exclude' : 'include'].push(...t.values);
		out.at.add(i);
	});
	return out;
}

export function picked(q: string, field: string): Picked {
	const { include, exclude } = held(terms(q), field);
	return { include, exclude };
}

/** The query without what the filter on this field holds. */
export function clear(q: string, field: string): string {
	const ps = terms(q);
	const { at } = held(ps, field);
	return ps.filter((_, i) => !at.has(i)).join(' ');
}

export const same = (a: string, b: string) => a.toLowerCase() === b.toLowerCase();

/** The query with a value kept, left out, or neither, by the filter on its field. */
export function choose(q: string, field: string, value: string, to: 'include' | 'exclude' | 'none'): string {
	const now = picked(q, field);
	const include = now.include.filter((v) => !same(v, value));
	const exclude = now.exclude.filter((v) => !same(v, value));
	if (to !== 'none') (to === 'include' ? include : exclude).push(value);
	let out = clear(q, field);
	if (include.length) out = toggle(out, `${field}:${include.map(quote).join(',')}`);
	if (exclude.length) out = toggle(out, `-${field}:${exclude.map(quote).join(',')}`);
	return out;
}

/** The terms no filter shows, with their place for without. */
export function others(q: string, fields: string[]): { text: string; index: number }[] {
	const ps = terms(q);
	const shown = fields.map((f) => held(ps, f).at);
	return ps.map((text, index) => ({ text, index })).filter(({ index }) => !shown.some((at) => at.has(index)));
}
