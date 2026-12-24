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
	if (s === '' || /[ \t,()"@]/.test(s) || s.includes('..') || /^[<>/]/.test(s)) {
		return '"' + s.replace(/\\/g, '\\\\').replace(/"/g, '\\"') + '"';
	}
	return s;
}
