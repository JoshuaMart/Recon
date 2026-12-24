// @ts-nocheck: run by node --test, whose types are not a dependency.
import assert from 'node:assert/strict';
import { test } from 'node:test';
import { sorted } from './sort.ts';

const rows = [
	{ name: 'b', at: 2 },
	{ name: 'C', at: -Infinity },
	{ name: 'a', at: -Infinity }
];
const by = { name: (r) => r.name, at: (r) => r.at };
const names = (sort) => sorted(rows, sort, by).map((r) => r.name).join('');

test('a column sorts both ways, and what ties keeps its order', () => {
	assert.equal(names('name'), 'abC');
	assert.equal(names('-name'), 'Cba');
	assert.equal(names('at'), 'Cab');
	assert.equal(names('-at'), 'bCa');
	assert.equal(names('nothing'), 'bCa');
});
