// @ts-nocheck: run by node --test, whose types are not a dependency.
import assert from 'node:assert/strict';
import { test } from 'node:test';
import { detail, diff, lineageText } from './change.ts';

test('the timeline gives the recorded values', () => {
	assert.equal(diff({ before: null, after: 'active' }), 'active');
	assert.equal(diff({ before: 'active', after: null }), 'active → —');
	assert.equal(diff({ before: ['1.1.1.1'], after: { a: 1 } }), '["1.1.1.1"] → {"a":1}');
});

test('the feed reads a small object as words', () => {
	assert.equal(detail({ kind: 'new_asset', before: null, after: { host: 'a' } }), '');
	assert.equal(detail({ kind: 'port_opened', before: null, after: { port: 80, tls: null } }), 'port 80, tls null');
	assert.equal(detail({ kind: 'dns_changed', before: ['1.1.1.1', '2.2.2.2'], after: [] }), '1.1.1.1, 2.2.2.2 → ');
	assert.equal(detail({ kind: 'http_changed', before: { a: 1, b: 2, c: 3, d: 4 }, after: { a: { b: 1 } } }), '{"a":1,"b":2,"c":3,"d":4} → a {"b":1}');
});

test('a step of the lineage leaves its run to the link', () => {
	assert.equal(lineageText({ step: 'passive_dns', run: 'r1', source: 'crtsh' }), 'passive dns (source crtsh)');
	assert.equal(lineageText({ run: 'r1' }), 'step');
});
