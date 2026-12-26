// @ts-nocheck: run by node --test, whose types are not a dependency.
import assert from 'node:assert/strict';
import { test } from 'node:test';
import { exportURL, searchURL } from './links.ts';

test('the address of a search leaves out what is the default', () => {
	assert.equal(searchURL(''), '/');
	assert.equal(searchURL('tag:"needs creds"'), '/?q=tag%3A%22needs+creds%22');
	assert.equal(searchURL('', 'hosts'), '/?view=hosts');
	assert.equal(searchURL('port:80', 'hosts', 'grid'), '/?q=port%3A80&view=hosts&layout=grid');
	assert.equal(searchURL('port:80', 'services', 'list'), '/?q=port%3A80');
});

test('an export names what it leaves out, and nothing when it is complete', () => {
	assert.equal(exportURL({ q: 'port:80', view: 'services', format: 'urls', omit: 'twins' }), '/api/search/export?q=port%3A80&view=services&format=urls&omit=twins');
	assert.equal(exportURL({ q: 'port:80', view: 'services', format: 'urls', omit: '' }), '/api/search/export?q=port%3A80&view=services&format=urls');
	assert.equal(exportURL({ q: '', view: 'hosts', omit: 'twins' }, '/count'), '/api/search/export/count?view=hosts&omit=twins');
});
