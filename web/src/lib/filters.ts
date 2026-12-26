export interface Filter {
	title: string;
	/** The field of the language it writes. */
	field: string;
	/** Whether a value the facet does not list can be typed. */
	free: boolean;
}

export interface Option {
	value: string;
	/** How it reads, when it is not as written. */
	label?: string;
	count?: number;
}

/** The filters of the search screen, one per facet of the server, which counts
 * their values. */
export const filters: (Filter & { facet: string })[] = [
	{ facet: 'programs', title: 'Program', field: 'program', free: true },
	{ facet: 'page_status', title: 'Status', field: 'page_status', free: false },
	{ facet: 'technologies', title: 'Technology', field: 'tech', free: true },
	{ facet: 'ports', title: 'Port', field: 'port', free: true },
	{ facet: 'cdn', title: 'CDN', field: 'cdn', free: true },
	{ facet: 'state', title: 'Lifecycle', field: 'state', free: false },
	{ facet: 'triage', title: 'Triage', field: 'triage', free: false }
];

/** The filters of the changes feed, which nothing counts. */
export const changeFilter: Filter = { title: 'Change', field: 'change', free: false };
export const programFilter: Filter = { title: 'Program', field: 'program', free: true };

/** The programs a filter offers: what the results count first, then the others. */
export function programOptions(programs: { name: string; state: string }[], counted: Option[] = []): Option[] {
	const known = new Set(counted.map((o) => o.value));
	const others = programs.filter((p) => p.state !== 'archived' && !known.has(p.name)).map((p) => p.name);
	return [...counted, ...others.sort((a, b) => a.localeCompare(b)).map((value) => ({ value }))];
}
