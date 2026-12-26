import type { Values } from './config.ts';

export interface Row {
	asset_id: string;
	program_id: string;
	program: string;
	kind: string;
	key: string;
	host: string;
	port: number | null;
	scheme: string | null;
	scope: string;
	lifecycle: string;
	status_code: number | null;
	title: string | null;
	/** The answer shown: the browser's, or the probe's until a render. */
	page_status: number | null;
	page_title: string | null;
	server: string | null;
	final_url: string | null;
	cdn: string | null;
	waf: string | null;
	country: string | null;
	technologies: string[];
	thumbnail: string | null;
	triage: string;
	first_seen: string;
	last_seen: string;
	last_changed: string | null;
	services?: string[];
}

export interface Page {
	query: string;
	view: string;
	rows: Row[];
	next?: string;
	limit: number;
}

export interface FacetValue {
	value: string;
	count: number;
	term: string;
}

export interface Program {
	id: string;
	origin: string;
	platform: string | null;
	slug: string | null;
	name: string;
	bounty: boolean | null;
	state: string;
	archived_by: string | null;
	auto_scan: string | null;
	effective_auto_scan: string;
	created_at: string;
	updated_at: string;
	open_rules?: number;
	wildcards?: number;
}

export interface Rule {
	id: string;
	kind: string;
	matcher: string;
	pattern: string;
	origin: string;
	note: string | null;
	valid_from: string;
	valid_to: string | null;
	in_force: boolean;
}

export interface Wildcard {
	id: string;
	program_id: string;
	program_name: string;
	platform: string | null;
	apex: string;
	active: boolean;
	auto_scan: string;
	ct_watch: boolean;
	last_recon_at: string | null;
	assets_found: number;
	created_at: string;
	ct: {
		watched_since: string;
		names: number;
		wildcards: number;
		dropped: number;
		last_name_at: string | null;
		last_wildcard_at: string | null;
	} | null;
}

export interface Run {
	id: string;
	program_id: string;
	kind: string;
	stage: string;
	wildcard_id: string | null;
	apex?: string;
	state: string;
	trigger: string;
	queued_at: string;
	started_at: string | null;
	finished_at: string | null;
	error: string | null;
	report?: Record<string, unknown>;
	ingest?: Record<string, unknown>;
}

export interface Change {
	id: number;
	asset_id: string;
	program_id: string;
	program: string;
	asset_kind: string;
	asset_key: string;
	kind: string;
	layer: string | null;
	before: unknown;
	after: unknown;
	run_id: string | null;
	at: string;
	unseen?: boolean;
}

export interface SavedSearch {
	id: string;
	name: string;
	query: string;
	view: string;
	alert: boolean;
	created_at: string;
	updated_at: string;
}

export interface Triage {
	asset_id: string;
	state: string;
	tags: string[];
	note: string | null;
	seen_at: string | null;
}

export interface Notification {
	id: number;
	kind: string;
	group_key: string;
	title: string;
	items: string[];
	total: number;
	link: string | null;
	created_at: string;
	due_at: string;
	sent_at: string | null;
	outcome: string | null;
	attempts: number;
	last_error: string | null;
}

export interface Health {
	status: string;
	version?: string;
	database?: string;
	sync?: string;
	render?: string;
	ct?: string;
	render_queue?: Record<string, number>;
}

export interface Tech {
	name: string;
	version?: string;
	category?: string;
	cpe?: string;
	proof?: unknown;
}

export interface Pivot {
	kind: string;
	value: string;
	others: number;
	programs: number;
	generic: boolean;
	query: string;
}

/** An asset one level under another. */
export interface Child {
	asset_id: string;
	kind: string;
	key: string;
	lifecycle: string;
	page_status: number | null;
	page_title: string | null;
}

/** The verification of one layer of an asset. */
export interface Layer {
	layer: string;
	informative_failures: number;
	non_informative_failures: number;
	first_failure_at: string | null;
	last_ok_at: string | null;
	last_checked_at: string;
}

export interface Screenshot {
	id: number;
	url: string;
	thumbnail_url: string;
	width: number;
	height: number;
	taken_at: string;
}

export interface Asset {
	asset: {
		id: string;
		program_id: string;
		kind: string;
		key: string;
		parent_id: string | null;
		discovery_source: string;
		lineage: Record<string, unknown>[] | null;
		scope: string;
		first_seen: string;
		last_seen: string;
	};
	current: Record<string, any>;
	technologies: Tech[];
	layers: Layer[];
	pivots: Pivot[];
	children: Child[];
	triage: Triage;
}

/** A change as the history of one asset gives it. */
export type AssetChange = Pick<Change, 'kind' | 'layer' | 'before' | 'after' | 'run_id' | 'at'>;

export interface Settings extends Values {
	/** The names given to Recon that are no setting. */
	ignored: { name: string; source: string }[];
	screenshots: { count: number; bytes: number };
}
