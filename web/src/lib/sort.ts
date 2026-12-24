/** The rows by one of their columns, the last one first when its name takes a
 * minus. Rows that tie, and a column nobody knows, keep the order given. */
export function sorted<T>(rows: T[], sort: string, by: Record<string, (row: T) => string | number>): T[] {
	const down = sort.startsWith('-');
	const get = by[down ? sort.slice(1) : sort];
	if (!get) return rows;
	return rows.toSorted((a, b) => {
		const [x, y] = down ? [get(b), get(a)] : [get(a), get(b)];
		if (typeof x === 'string' && typeof y === 'string') return x.localeCompare(y);
		return x < y ? -1 : x > y ? 1 : 0;
	});
}
