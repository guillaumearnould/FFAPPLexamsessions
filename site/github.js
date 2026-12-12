// Reads and writes config.json through the GitHub contents API. The token is
// only ever sent to api.github.com.

import { formatConfig, isConfig } from './lib.js';

const API = 'https://api.github.com';
const BRANCH = 'main';
const COMMIT_MESSAGE = 'chore: update watch config';

export class ConflictError extends Error {}

export function isRepository(name) {
  return /^[\w.-]+\/[\w.-]+$/.test(name ?? '');
}

async function request(repository, token, query, init) {
  let response;
  try {
    response = await fetch(`${API}/repos/${repository}/contents/config.json${query}`, {
      ...init,
      cache: 'no-store',
      headers: {
        Accept: 'application/vnd.github+json',
        Authorization: `Bearer ${token}`,
        'X-GitHub-Api-Version': '2022-11-28',
      },
    });
  } catch {
    throw new Error('GitHub est injoignable.');
  }
  if (response.ok) return response.json();
  switch (response.status) {
    case 401:
      throw new Error('Token refusé : il est invalide ou expiré.');
    case 403:
    case 404:
      throw new Error('Accès refusé : vérifier que le token cible ce dépôt avec la permission Contents en écriture.');
    case 409:
      throw new ConflictError('config.json a changé entre-temps.');
    default:
      throw new Error(`GitHub a répondu ${response.status}.`);
  }
}

export async function readConfig(repository, token) {
  const file = await request(repository, token, `?ref=${BRANCH}`);
  let config;
  try {
    const bytes = Uint8Array.from(atob(file.content.replace(/\s/g, '')), (c) => c.charCodeAt(0));
    config = JSON.parse(new TextDecoder().decode(bytes));
  } catch {
    config = null;
  }
  if (!isConfig(config)) throw new Error('Le config.json du dépôt est invalide.');
  return { config, sha: file.sha };
}

/** Commits the configuration; sha must be the version it was based on. */
export async function writeConfig(repository, token, config, sha) {
  const bytes = new TextEncoder().encode(formatConfig(config));
  const result = await request(repository, token, '', {
    method: 'PUT',
    body: JSON.stringify({
      message: COMMIT_MESSAGE,
      content: btoa(Array.from(bytes, (b) => String.fromCharCode(b)).join('')),
      branch: BRANCH,
      sha,
    }),
  });
  return { sha: result.content.sha, commitURL: result.commit.html_url };
}
