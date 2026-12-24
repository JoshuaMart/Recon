export interface Filter {
	/** The facet that counts its values. */
	facet: string;
	title: string;
	/** The field of the language it writes. */
	field: string;
	/** Whether a value the facet does not list can be typed. */
	free: boolean;
}

/** The filters of the search screen, one per facet of the server. */
export const filters: Filter[] = [
	{ facet: 'programs', title: 'Program', field: 'program', free: true },
	{ facet: 'status', title: 'Status', field: 'status', free: false },
	{ facet: 'technologies', title: 'Technology', field: 'tech', free: true },
	{ facet: 'ports', title: 'Port', field: 'port', free: true },
	{ facet: 'cdn', title: 'CDN', field: 'cdn', free: true },
	{ facet: 'state', title: 'Lifecycle', field: 'state', free: false },
	{ facet: 'triage', title: 'Triage', field: 'triage', free: false }
];
