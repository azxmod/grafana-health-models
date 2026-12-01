/** Checks of the datasource's settings the backend also makes (it refuses them on Save & test). */

/**
 * What is wrong with Grafana's internal address, '' when it is fine (or empty). The plugin sends its service account
 * token to it, so only an http or https address with a host, without user info, query or fragment
 * (pkg/platform/grafanaurl).
 */
export function grafanaUrlError(value: string | undefined): string {
  const v = (value ?? '').trim();
  if (v === '') {
    return '';
  }
  let u: URL;
  try {
    u = new URL(v);
  } catch {
    return 'Not an address. Use one such as http://localhost:3000/';
  }
  if (u.protocol !== 'http:' && u.protocol !== 'https:') {
    return 'The address must start with http:// or https://';
  }
  if (u.username || u.password) {
    return 'The address must not contain a user name or password';
  }
  if (u.search || u.hash || v.includes('?') || v.includes('#')) {
    return 'The address must not contain a query or a fragment';
  }
  return '';
}
