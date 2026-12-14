import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { afterEach, test } from 'node:test';

import { ConflictError, isRepository, readConfig, startWatch, writeConfig } from '../site/github.js';
import { withMode } from '../site/lib.js';

const published = JSON.parse(readFileSync(new URL('../testdata/config.json', import.meta.url), 'utf8'));
const realFetch = globalThis.fetch;
afterEach(() => {
  globalThis.fetch = realFetch;
});

function reply(status, body) {
  const calls = [];
  globalThis.fetch = async (url, init) => {
    calls.push({ url, init });
    return new Response(status === 204 ? null : JSON.stringify(body), { status });
  };
  return calls;
}

test('read then write round trip', async () => {
  const draft = withMode(published, 'Aéroclub d’Été', 'include');
  const put = reply(200, { content: { sha: 'new' }, commit: { html_url: 'https://github.com/o/r/commit/1' } });
  assert.deepEqual(await writeConfig('o/r', 'secret', draft, 'old'), {
    sha: 'new',
    commitURL: 'https://github.com/o/r/commit/1',
  });
  const [{ url, init }] = put;
  assert.equal(url, 'https://api.github.com/repos/o/r/contents/config.json');
  assert.equal(init.method, 'PUT');
  assert.equal(init.headers.Authorization, 'Bearer secret');
  const body = JSON.parse(init.body);
  assert.equal(body.sha, 'old');
  assert.equal(body.branch, 'main');

  reply(200, { sha: 'new', content: body.content.replace(/(.{60})/g, '$1\n') });
  assert.deepEqual(await readConfig('o/r', 'secret'), { config: draft, sha: 'new' });
});

test('errors', async () => {
  reply(409, {});
  await assert.rejects(writeConfig('o/r', 'secret', published, 'old'), ConflictError);
  for (const status of [401, 403, 404, 500]) {
    reply(status, {});
    await assert.rejects(readConfig('o/r', 'secret'), (e) => !(e instanceof ConflictError) && !e.message.includes('secret'));
  }
  reply(200, { sha: 'x', content: btoa('{}') });
  await assert.rejects(readConfig('o/r', 'secret'), /invalide/);
});

test('startWatch', async () => {
  const calls = reply(204);
  assert.equal(await startWatch('o/r', 'secret'), 'https://github.com/o/r/actions/workflows/watch.yml');
  const [{ url, init }] = calls;
  assert.equal(url, 'https://api.github.com/repos/o/r/actions/workflows/watch.yml/dispatches');
  assert.equal(init.method, 'POST');
  assert.equal(init.headers.Authorization, 'Bearer secret');
  assert.deepEqual(JSON.parse(init.body), { ref: 'main' });

  reply(200, { html_url: 'https://github.com/o/r/actions/runs/1' });
  assert.equal(await startWatch('o/r', 'secret'), 'https://github.com/o/r/actions/runs/1');

  reply(403, {});
  await assert.rejects(startWatch('o/r', 'secret'), /permission Actions/);
});

test('isRepository', () => {
  assert.equal(isRepository('owner/repo.name'), true);
  for (const name of ['', undefined, 'owner', 'a/b/c', 'a/b?x']) assert.equal(isRepository(name), false);
});
