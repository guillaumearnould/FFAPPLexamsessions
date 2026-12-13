// Opens the file sealed by internal/vault: salt, nonce, then gzipped JSON
// encrypted with AES-256-GCM under a PBKDF2 key.

const ITERATIONS = 600_000;
const SALT_SIZE = 16;
const NONCE_SIZE = 12;

export class PasswordError extends Error {}

/** password is a string, sealed an ArrayBuffer. */
export async function open(password, sealed) {
  const bytes = new Uint8Array(sealed);
  const salt = bytes.subarray(0, SALT_SIZE);
  const iv = bytes.subarray(SALT_SIZE, SALT_SIZE + NONCE_SIZE);
  const text = new TextEncoder().encode(password.trim().normalize('NFC'));
  const secret = await crypto.subtle.importKey('raw', text, 'PBKDF2', false, ['deriveKey']);
  const key = await crypto.subtle.deriveKey(
    { name: 'PBKDF2', hash: 'SHA-256', salt, iterations: ITERATIONS },
    secret,
    { name: 'AES-GCM', length: 256 },
    false,
    ['decrypt'],
  );
  let packed;
  try {
    packed = await crypto.subtle.decrypt({ name: 'AES-GCM', iv }, key, bytes.subarray(SALT_SIZE + NONCE_SIZE));
  } catch {
    throw new PasswordError('Mot de passe incorrect.');
  }
  return new Response(new Blob([packed]).stream().pipeThrough(new DecompressionStream('gzip'))).json();
}
