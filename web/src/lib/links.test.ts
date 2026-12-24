// @ts-nocheck: run by node --test, whose types are not a dependency.
import assert from 'node:assert/strict';
import { test } from 'node:test';
import { searchURL } from './links.ts';

test('the address of a search leaves out what is the default', () => {
	assert.equal(searchURL(''), '/');
	assert.equal(searchURL('tag:"needs creds"'), '/?q=tag%3A%22needs+creds%22');
	assert.equal(searchURL('', 'hosts'), '/?view=hosts');
	assert.equal(searchURL('port:80', 'hosts', 'grid'), '/?q=port%3A80&view=hosts&layout=grid');
	assert.equal(searchURL('port:80', 'services', 'list'), '/?q=port%3A80');
});
