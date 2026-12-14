// Reads and writes config.json and starts the watch workflow through the GitHub
// API. The token is only ever sent to api.github.com.

import { formatConfig, isConfig } from './lib.js';

const API = 'https://api.github.com';
const BRANCH = 'main';
const WORKFLOW = 'watch.yml';
const COMMIT_MESSAGE = 'chore: update watch config';

export class ConflictError extends Error {}

export function isRepository(name) {
  return /^[\w.-]+\/[\w.-]+$/.test(name ?? '');
}

async function request(repository, token, path, permission, init) {
  let response;
  try {
    response = await fetch(`${API}/repos/${repository}/${path}`, {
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
  if (response.ok) return response.status === 204 ? null : response.json();
  switch (response.status) {
    case 401:
      throw new Error('Token refusé : il est invalide ou expiré.');
    case 403:
    case 404:
      throw new Error(`Accès refusé : vérifier que le token cible ce dépôt avec la permission ${permission} en écriture.`);
    case 409:
      throw new ConflictError('config.json a changé entre-temps.');
    default:
      throw new Error(`GitHub a répondu ${response.status}.`);
  }
}

const configRequest = (repository, token, query, init) =>
  request(repository, token, `contents/config.json${query}`, 'Contents', init);

export async function readConfig(repository, token) {
  const file = await configRequest(repository, token, `?ref=${BRANCH}`);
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
  const result = await configRequest(repository, token, '', {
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

/** Starts a watch run; returns its URL, or the workflow page when GitHub sends none. */
export async function startWatch(repository, token) {
  const run = await request(repository, token, `actions/workflows/${WORKFLOW}/dispatches`, 'Actions', {
    method: 'POST',
    body: JSON.stringify({ ref: BRANCH }),
  });
  return run?.html_url ?? `https://github.com/${repository}/actions/workflows/${WORKFLOW}`;
}
