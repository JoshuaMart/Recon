// @ts-nocheck: run by node --test, whose types are not a dependency.
import assert from 'node:assert/strict';
import { test } from 'node:test';
import { ago, bytes, count, daysSince, displayKey, duration, evidence, splitTech, statusTone } from './format.ts';

const now = Date.parse('2026-10-24T12:00:00Z');
const before = (seconds: number) => new Date(now - seconds * 1000).toISOString();

test('an age reads in its largest whole unit, and never rounds up to the next', () => {
	const [m, h, d] = [60, 3600, 86400];
	for (const [seconds, want] of [
		[0, 'just now'],
		[59.9, '59 seconds ago'],
		[m, '1 minute ago'],
		[59.9 * m, '59 minutes ago'],
		[23.9 * h, '23 hours ago'],
		[3 * d, '3 days ago'],
		[29.9 * d, '29 days ago'],
		[400 * d, '1 year ago'],
		[-10, 'in a moment'],
		[-2 * h, 'in 2 hours']
	]) {
		assert.equal(ago(before(seconds), now), want, `${seconds} s`);
	}
	assert.equal(ago(null, now), 'never');
	assert.equal(daysSince(before(1.9 * d), now), 1);
	assert.equal(daysSince(null, now), null);
});

test('a run lasts what separates its two dates', () => {
	const from = before(0);
	const after = (s: number) => new Date(now + s * 1000).toISOString();
	assert.equal(duration(from, after(59)), '59s');
	assert.equal(duration(from, after(61)), '1m 1s');
	assert.equal(duration(from, after(3 * 3600 + 5 * 60 + 9)), '3h 5m');
	assert.equal(duration(null, null), '—');
});

test('numbers are cut for the eye', () => {
	assert.equal(count(1234567).replace(/\s/g, ' '), '1 234 567');
	assert.equal(bytes(512), '512 B');
	assert.equal(bytes(1536), '1.5 KB');
	assert.equal(bytes(20 * 1024 * 1024), '20 MB');
});

test('a technology is cut at its last @, a scoped package keeps its own', () => {
	assert.deepEqual(splitTech('nginx@1.22.1'), { name: 'nginx', version: '1.22.1' });
	assert.deepEqual(splitTech('jQuery'), { name: 'jQuery', version: '' });
	assert.deepEqual(splitTech('@vue/runtime@3.5'), { name: '@vue/runtime', version: '3.5' });
	assert.deepEqual(splitTech('@vue/runtime'), { name: '@vue/runtime', version: '' });
});

test('only a service loses its protocol', () => {
	assert.equal(displayKey('service', 'a.test:443/tcp'), 'a.test:443');
	assert.equal(displayKey('url', 'https://a.test/tcp'), 'https://a.test/tcp');
});

test('the tone of a status changes at its class', () => {
	assert.deepEqual([null, 200, 299, 301, 404, 499, 500].map(statusTone), ['', 'ok', 'ok', 'info', 'warn', 'warn', 'bad']);
});

test('the evidence of a technology is one entry per proof', () => {
	assert.deepEqual(evidence({ headers: ['server: nginx'], script_src: ['/a.js', '/b.js'] }), [
		{ from: 'headers', value: 'server: nginx' },
		{ from: 'script src', value: '/a.js' },
		{ from: 'script src', value: '/b.js' }
	]);
	assert.deepEqual(evidence(null), []);
	assert.deepEqual(evidence({ body: null, js: [{ a: 1 }] }), [
		{ from: 'body', value: 'null' },
		{ from: 'js', value: '{"a":1}' }
	]);
});
