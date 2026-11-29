import { test } from 'node:test';
import { strict as assert } from 'node:assert';
import { createPageCache } from '../src/runtime/page-cache.ts';

test('revisiting a menu returns recent data immediately and expires it later', () => {
  let now = 1000;
  const cache = createPageCache(() => now, 15_000);
  cache.set('admin', { title: 'Admin' });
  assert.deepEqual(cache.get('admin'), { title: 'Admin' });
  now += 15_001;
  assert.equal(cache.get('admin'), undefined);
});

test('a mutation invalidates previously visited menu data', () => {
  const cache = createPageCache();
  cache.set('admin', { title: 'Admin' });
  cache.clear();
  assert.equal(cache.get('admin'), undefined);
});
