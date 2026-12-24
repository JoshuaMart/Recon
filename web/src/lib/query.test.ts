// @ts-nocheck: run by node --test, whose types are not a dependency.
import assert from 'node:assert/strict';
import { test } from 'node:test';
import { choose, clear, correct, isTerm, others, picked, quote, terms, toggle, without } from './query.ts';

test('a query is cut into its terms', () => {
	for (const [q, want] of [
		['', []],
		['  tech:nginx   status:2xx ', ['tech:nginx', 'status:2xx']],
		['title:"Sign in" -cdn:*', ['title:"Sign in"', '-cdn:*']],
		['title:"say \\"hi there\\"" port:80', ['title:"say \\"hi there\\""', 'port:80']],
		['title:/sign (in|up)/ port:80', ['title:/sign (in|up)/', 'port:80']],
		['title:/a\\/b c/,"x y" port:80', ['title:/a\\/b c/,"x y"', 'port:80']],
		['final_url:*/login* port:80', ['final_url:*/login*', 'port:80']],
		['(port:80 OR port:443) scope:in', ['(port:80 OR port:443)', 'scope:in']],
		['NOT cdn:* port:80', ['NOT cdn:*', 'port:80']],
		['port:80 NOT  (a:b OR c:d)', ['port:80', 'NOT (a:b OR c:d)']],
		['title:"a OR b" port:80', ['title:"a OR b"', 'port:80']],
		['port:80 OR port:443', ['port:80 OR port:443']]
	]) {
		assert.deepEqual(terms(q), want, q);
	}
});

test('a term added to alternatives narrows them all', () => {
	const q = toggle('port:80 OR port:443', 'program:x');
	assert.equal(q, '(port:80 OR port:443) program:x');
	assert.equal(toggle(q, 'program:x'), '(port:80 OR port:443)');
	assert.equal(toggle('', 'port:80'), 'port:80');
	assert.equal(toggle('port:80 status:2xx', 'port:80'), 'status:2xx');
});

test('removing a piece leaves a query that parses', () => {
	assert.equal(without('port:80 OR port:443', 0), '');
	assert.equal(without('NOT cdn:* port:80', 0), 'port:80');
	assert.equal(without('title:/sign in/ port:80', 1), 'title:/sign in/');
});

test('alternatives are not a term', () => {
	assert.equal(isTerm('change:new_asset OR port:80'), false);
	assert.equal(isTerm('(a:b OR c:d)'), true);
});

test('a suggestion replaces what was refused', () => {
	assert.equal(correct('techs:nginx port:80', 'techs', 'tech'), 'tech:nginx port:80');
	assert.equal(correct('has:favicn port:80', 'has:favicn', 'favicon'), 'has:favicon port:80');
});

test('a literal is quoted as the server prints it', () => {
	for (const [s, want] of [
		['nginx', 'nginx'],
		['needs creds', '"needs creds"'],
		['', '""'],
		['a"b\\c d', '"a\\"b\\\\c d"'],
		['1..2', '"1..2"'],
		['/x/', '"/x/"'],
		['>5', '">5"'],
		['a@b', '"a@b"']
	]) {
		assert.equal(quote(s), want, s);
	}
});

test('two values of one filter are alternatives, not two demands', () => {
	const q = choose('status:2xx title:*admin*', 'status', '4xx', 'include');
	assert.equal(q, 'title:*admin* status:2xx,4xx');
	assert.deepEqual(picked(q, 'status'), { include: ['2xx', '4xx'], exclude: [] });
	assert.equal(choose(q, 'status', '2XX', 'none'), 'title:*admin* status:4xx');
	assert.equal(clear(q, 'status'), 'title:*admin*');
});

test('a value is kept or left out, never both', () => {
	assert.equal(choose('cdn:cloudflare,fastly', 'cdn', 'cloudflare', 'exclude'), 'cdn:fastly -cdn:cloudflare');
	assert.equal(choose('-cdn:a NOT cdn:b', 'cdn', 'c', 'exclude'), '-cdn:a,b,c');
	assert.equal(choose('-cdn:a', 'cdn', 'a', 'include'), 'cdn:a');
});

test('a filter reads back the values it quoted', () => {
	for (const name of ['Acme, Inc.', 'a "b" \\c', '1..2', 'x@y']) {
		assert.deepEqual(picked(choose('', 'program', name, 'include'), 'program').include, [name], name);
	}
});

test('a filter leaves alone what it cannot show', () => {
	for (const q of ['status:>400', 'status:400..499', 'tech:nginx@1.24', 'tech:/ng.*/', 'status:2xx OR port:80', '(tech:a OR tech:b)', 'tech:a,b@1']) {
		assert.deepEqual(picked(q, q.startsWith('status') ? 'status' : 'tech'), { include: [], exclude: [] }, q);
	}
	assert.equal(choose('status:2xx OR port:80', 'status', '4xx', 'include'), '(status:2xx OR port:80) status:4xx');
});

test('what no filter shows stays a term, with its place in the query', () => {
	const q = 'tech:nginx title:x tech:php -tech:apache';
	assert.deepEqual(others(q, ['tech']), [
		{ text: 'title:x', index: 1 },
		{ text: 'tech:php', index: 2 }
	]);
	assert.deepEqual(picked(q, 'tech'), { include: ['nginx'], exclude: ['apache'] });
});
