import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { test } from 'node:test';

import { open, PasswordError } from '../site/vault.js';

// Written by the Go tests: go test ./internal/vault -update
const sealed = readFileSync(new URL('../testdata/sealed.bin', import.meta.url));

test('opens what the watcher sealed', async () => {
  assert.deepEqual(await open(' mot de passe de test\n', sealed), { message: "données d'été" });
});

test('rejects a wrong password', async () => {
  await assert.rejects(open('mot de passe de tes', sealed), PasswordError);
});
