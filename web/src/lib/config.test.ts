// @ts-nocheck: run by node --test, whose types are not a dependency.
import assert from 'node:assert/strict';
import { test } from 'node:test';
import { allGroups, get, goDuration, groups } from './config.ts';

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
