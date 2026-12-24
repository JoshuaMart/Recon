// @ts-nocheck: run by node --test, whose types are not a dependency.
// What the interface copies from the server by hand: a kind or a facet added on
// one side only would be missing from the screens without a word.
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { test } from 'node:test';
import { changeKinds } from './change.ts';
import { groups } from './config.ts';
import { filters } from './filters.ts';

const read = (path: string) => readFileSync(new URL('../../../' + path, import.meta.url), 'utf8');

/** The strings of a declaration, from what opens it to the line that closes it. */
function strings(path: string, start: string, end: string, each = /["']([^"']+)["']/g): string[] {
	const source = read(path);
	const from = source.indexOf(start);
	assert.notEqual(from, -1, `${path} has no ${start}`);
	const body = source.slice(from + start.length, source.indexOf(end, from));
	const found = [...body.matchAll(each)].map((m) => m[1]);
	assert.notEqual(found.length, 0, `nothing read after ${start} in ${path}`);
	return found;
}

test('every kind of change can be picked in the feed', () => {
	assert.deepEqual(changeKinds, strings('internal/search/feed.go', 'ChangeKinds = []string{', '\n}'));
});

test('every facet the server counts is shown', () => {
	// Its name and the field a value turns into: with another field, a filter would not see its own terms.
	const read = (each: RegExp) => strings('internal/search/facets.go', 'var facets = []struct {', '\n}\n', each);
	const names = read(/^\t\{"(\w+)"/gm);
	const fields = read(/^\t\{"\w+", ".*?", "(\w+)"/gm);
	const served = names.map((name, i) => `${name} ${fields[i]}`);
	assert.deepEqual(filters.map((f) => `${f.facet} ${f.field}`).toSorted(), served.toSorted());
});

test('every triage state has its button', () => {
	assert.deepEqual(
		strings('web/src/routes/assets/[id]/TriagePanel.svelte', 'const states', '];', /\['(\w+)'/g),
		strings('internal/api/triage.go', 'triageStates = []string{', '}')
	);
});

test('every setting shown exists', () => {
	const settings = new Set<string>();
	let section = '';
	for (const line of read('config.example.yml').split('\n')) {
		const [, indent, key] = line.match(/^( {0,2})(\w+):/) ?? [];
		if (!key) continue;
		if (!indent) section = key;
		settings.add(indent ? `${section}.${key}` : key);
	}
	const shown = groups.flatMap((g) => g.rows.map((r) => r.key));
	assert.deepEqual(shown.filter((k) => !settings.has(k)), []);
	assert.equal(new Set(shown).size, shown.length, 'a setting is shown twice');
});
