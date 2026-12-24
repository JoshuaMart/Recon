// @ts-nocheck: run by node --test, whose types are not a dependency.
import assert from 'node:assert/strict';
import { test } from 'node:test';
import { allGroups, fileOnly, find, get, goDuration, groups, isChanged, pieces, shortDuration, show, showDefault, variable, written } from './config.ts';

test('a setting no group names shows under Other', () => {
	const config = {
		public_url: 'http://localhost',
		http: { addr: ':8080' },
		new: { token: { set: true }, on: false, list: [1], deep: { url: 'x' } }
	};
	const other = allGroups(config).at(-1);
	assert.equal(other.title, 'Other');
	assert.deepEqual(other.rows, [
		{ key: 'new.token', label: 'token', kind: 'secret' },
		{ key: 'new.on', label: 'on', kind: 'flag' },
		{ key: 'new.list', label: 'list', kind: 'mono' },
		{ key: 'new.deep.url', label: 'url', kind: 'mono' }
	]);
	assert.equal(allGroups({ http: { addr: ':8080' } }), groups);
});

test('a dotted key is read, or undefined', () => {
	assert.equal(get({ http: { addr: ':8080' } }, 'http.addr'), ':8080');
	assert.equal(get({}, 'http.addr'), undefined);
});

test('a Go duration reads in its largest whole unit', () => {
	for (const [v, want] of [
		['504h0m0s', '21 days'],
		['24h0m0s', '24 hours'],
		['1h0m0s', '1 hour'],
		['1h30m0s', '90 minutes'],
		['1m0s', '1 minute'],
		['90s', '90 seconds'],
		['500ms', '500ms']
	]) {
		assert.equal(goDuration(v), want, v);
	}
});

test('what is shown in words is also given as it is written', () => {
	for (const [v, want] of [['504h0m0s', '504h'], ['1h30m0s', '1h30m'], ['1m30s', '1m30s'], ['10m0s', '10m'], ['30s', '30s'], ['0s', '0s'], ['1h0m5s', '1h0m5s']]) {
		assert.equal(shortDuration(v), want, v);
	}
	assert.equal(show('share', 0.055), '5.5%');
	assert.equal(written('share', 0.055), '0.055');
	assert.equal(show('text', 'on_new'), 'on_new');
	assert.equal(written('text', 'on_new'), '');
	assert.equal(show('text', 0), '0');
	assert.equal(show('mono', []), 'not set');
});

const values = {
	config: {
		scopes_extractor: { max_removed_ratio: 0.25 },
		discovery: { auto_scan: 'off', ports: [80, 81] },
		render: { browsers: ['http://a:1'], periodic: '504h0m0s' },
		verification: { dead_origins: [] },
		notify: { webhook_url: { set: true } }
	},
	defaults: {
		scopes_extractor: { max_removed_ratio: 0.5 },
		discovery: { auto_scan: 'off', ports: [80, 443] },
		render: { browsers: [], periodic: '504h0m0s' },
		verification: { dead_origins: [{ name: 'x', statuses: [521] }] },
		notify: { webhook_url: { set: false } }
	},
	sources: {}
};
const row = (key) => groups.flatMap((g) => g.rows).find((r) => r.key === key);

test('a variable is named as the server reads it, and not for what it cannot hold', () => {
	assert.equal(variable('scopes_extractor.max_removed_ratio'), 'RECON_SCOPES_EXTRACTOR__MAX_REMOVED_RATIO');
	assert.equal(variable('public_url'), 'RECON_PUBLIC_URL');
	assert.ok(fileOnly(values, 'discovery.ports'));
	assert.ok(fileOnly(values, 'verification.dead_origins'), 'emptied, it is still a list of objects');
	assert.ok(!fileOnly(values, 'render.browsers'), 'texts, separated by commas');
	assert.ok(!fileOnly(values, 'discovery.auto_scan'));
});

test('a changed setting gives its default', () => {
	assert.ok(isChanged(values, 'notify.webhook_url'));
	assert.ok(!isChanged(values, 'render.periodic'));
	assert.equal(showDefault(values, row('scopes_extractor.max_removed_ratio')), '50%');
	assert.equal(showDefault(values, row('render.browsers')), '');
	assert.equal(showDefault(values, row('discovery.ports')), '2 ports, 81 added, 443 removed');
	const many = { config: { discovery: { ports: [80] } }, defaults: { discovery: { ports: [80, 1, 2, 3, 4, 5, 6, 7, 8, 9] } }, sources: {} };
	assert.equal(showDefault(many, row('discovery.ports')), '10 ports, 9 removed');
	assert.equal(showDefault(values, row('verification.dead_origins')), 'x (521)');
});

test('a setting is found by its name, its variable, its value or its group', () => {
	const all = groups.map((g) => ({ ...g, rows: g.rows.filter((r) => get(values.config, r.key) !== undefined) })).filter((g) => g.rows.length);
	const keys = (...args) => find(all, values, ...args).flatMap((g) => g.rows.map((r) => r.key));
	assert.deepEqual(keys('RECON_RENDER__PERIODIC'), ['render.periodic']);
	assert.deepEqual(keys('21 days'), ['render.periodic']);
	assert.deepEqual(keys('screenshots browsers'), ['render.browsers']);
	assert.deepEqual(keys('', true), ['scopes_extractor.max_removed_ratio', 'discovery.ports', 'verification.dead_origins', 'render.browsers', 'notify.webhook_url']);
	assert.deepEqual(find(all, values, 'nothing like it'), []);
});

test('a line ends after a separator, never inside a version', () => {
	assert.deepEqual(pieces('http://a.test/b_c'), ['http://', 'a.', 'test/', 'b_', 'c']);
	assert.deepEqual(pieces('RECON_LOG__LEVEL'), ['RECON_', 'LOG__', 'LEVEL']);
	assert.deepEqual(pieces('Safari/537.36'), ['Safari/537.36']);
});
