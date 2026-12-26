// @ts-nocheck: run by node --test, whose types are not a dependency.
import assert from 'node:assert/strict';
import { test } from 'node:test';
import { byDay, isCut, lineageText, parts } from './change.ts';

test('a change says when its short form leaves something out', () => {
	const values = (n) => Array.from({ length: n }, (_, i) => 'v' + i);
	assert.equal(isCut([{ name: 'title', from: 'A', to: 'B' }, { name: 'scripts', gone: values(3), came: [] }]), false);
	assert.equal(isCut(values(5).map((name) => ({ name, to: '1' }))), true);
	assert.equal(isCut([{ name: 'scripts', gone: [], came: values(4) }]), true);
	assert.equal(isCut([{ name: 'csp', from: 'x'.repeat(60), to: 'y'.repeat(60) }]), true);
	assert.equal(isCut([{ name: 'scripts', gone: ['x'.repeat(120)], came: [] }]), true);
});

test('the feed gives what moved, not the whole observation', () => {
	const http = { scheme: 'https', status_code: 200, title: 'Admin', tls: { issuer: 'R3', not_after: '2026-01-01' } };
	assert.deepEqual(
		parts({ kind: 'http_changed', before: http, after: { ...http, status_code: 302, title: undefined, tls: { issuer: 'R3', not_after: '2026-04-01' } } }),
		[
			{ name: 'status code', from: '200', to: '302' },
			{ name: 'title', from: 'Admin', to: undefined },
			{ name: 'not after', from: '2026-01-01', to: '2026-04-01' }
		]
	);
	assert.deepEqual(parts({ kind: 'dns_changed', before: { status: 'live', addresses: ['1.1.1.1', '2.2.2.2'] }, after: { status: 'live', addresses: ['2.2.2.2'], cname: ['a.b'] } }), [
		{ name: 'addresses', gone: ['1.1.1.1'], came: [] },
		{ name: 'cname', gone: [], came: ['a.b'] }
	]);
	assert.deepEqual(parts({ kind: 'dns_changed', before: { cname: ['a', 'b'] }, after: { cname: ['b', 'a'] } }), [{ name: 'cname', from: 'a, b', to: 'b, a' }]);
});

test('a render compares the page it ended on, and leaves technologies to their own changes', () => {
	const last = { url: 'https://a/', status_code: 200, title: 'Portal', headers: { server: 'nginx' } };
	const before = { chain: [last], technologies: [{ name: 'PHP' }], scripts: [{ url: '/a.js', hash: '1' }, { url: '/b.js' }] };
	const after = {
		chain: [{ url: 'https://old/', status_code: 301 }, { ...last, title: 'Portal v2', headers: { server: 'caddy' } }],
		scripts: [{ url: '/a.js', hash: '2' }]
	};
	assert.deepEqual(parts({ kind: 'render_changed', before, after }), [
		{ name: 'title', from: 'Portal', to: 'Portal v2' },
		{ name: 'server', from: 'nginx', to: 'caddy' },
		{ name: 'redirects', gone: [], came: ['https://old/'] },
		{ name: 'scripts', gone: ['/b.js'], came: ['/a.js (changed)'] }
	]);
});

test('what says the most comes first, whatever the order of the keys', () => {
	// As jsonb gives them: the shortest first.
	const before = { tls: { sans: ['a'] }, title: 'A', scheme: 'http', status_code: 200 };
	const after = { tls: { sans: ['b'] }, title: 'B', scheme: 'https', status_code: 500 };
	assert.deepEqual(parts({ kind: 'http_changed', before, after }).map((p) => p.name), ['status code', 'title', 'scheme', 'sans']);
});

test('a change that holds one value gives it bare', () => {
	assert.deepEqual(parts({ kind: 'new_asset', before: null, after: { host: 'a' } }), []);
	assert.deepEqual(parts({ kind: 'port_opened', before: null, after: { port: 80 } }), [{ name: '', from: undefined, to: '80' }]);
	assert.deepEqual(parts({ kind: 'lifecycle_changed', before: { lifecycle: 'active' }, after: { lifecycle: 'inactive' } }), [{ name: '', from: 'active', to: 'inactive' }]);
	assert.deepEqual(parts({ kind: 'tech_version_changed', before: { name: 'nginx', version: '' }, after: { name: 'nginx', version: '1.25', precision: 'x' } }), [
		{ name: 'nginx', from: undefined, to: '1.25' }
	]);
	assert.deepEqual(parts({ kind: 'tech_removed', before: { name: 'nginx', version: '1' }, after: null }), [{ name: 'nginx', from: '1', to: undefined }]);
});

test('the feed is cut by day, then by asset in a row', () => {
	const now = new Date(2026, 11, 24, 12).getTime();
	const at = (d, h) => new Date(2026, 11, d, h).toISOString();
	const days = byDay(
		[
			{ asset_id: 'a', at: at(24, 9), unseen: false },
			{ asset_id: 'a', at: at(24, 9), unseen: true },
			{ asset_id: 'b', at: at(24, 8) },
			{ asset_id: 'a', at: at(24, 1) },
			{ asset_id: 'a', at: at(23, 23) },
			{ asset_id: 'a', at: at(21, 10) }
		],
		now
	);
	assert.deepEqual(days.map((d) => [d.day, d.assets.map((m) => m.first.asset_id + m.changes.length)]), [
		['Today', ['a2', 'b1', 'a1']],
		['Yesterday', ['a1']],
		['Monday 21 December', ['a1']]
	]);
	assert.equal(days[0].assets[0].unseen, true);
	assert.equal(days[0].assets[1].unseen, false);
});

test('a step of the lineage leaves its run to the link', () => {
	assert.equal(lineageText({ step: 'passive_dns', run: 'r1', source: 'crtsh' }), 'passive dns (source crtsh)');
	assert.equal(lineageText({ run: 'r1' }), 'step');
});
