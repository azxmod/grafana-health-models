import type { APIRequestContext, Browser } from '@playwright/test';

// Users and service accounts for the specs, made through Grafana's admin API with unique names and removed in the
// caller's `finally` (or the fixture's teardown). fixtures.ts builds the worker users on these.

export const grafanaURL = process.env.GRAFANA_URL || 'http://localhost:3000';

export const basic = (login: string, password: string) =>
  `Basic ${Buffer.from(`${login}:${password}`).toString('base64')}`;

const rootAuth = { Authorization: basic('admin', 'admin'), 'Content-Type': 'application/json' };

/** A call to Grafana as the root admin; throws on a status that is not 2xx, answers the JSON body (or {}). */
export async function grafana(method: string, path: string, body?: object) {
  const r = await fetch(`${grafanaURL}${path}`, { method, headers: rootAuth, body: body && JSON.stringify(body) });
  if (!r.ok) {
    throw new Error(`${method} ${path}: ${r.status} ${await r.text()}`);
  }
  return r.json().catch(() => ({}));
}

/** Makes a Viewer user (email `<login>@example.com`) through `request`, which must be an admin's; answers its ID. */
export async function createUser(request: APIRequestContext, login: string, password: string): Promise<number> {
  const r = await request.post('/api/admin/users', {
    data: { name: login, login, email: `${login}@example.com`, password },
  });
  if (!r.ok()) {
    throw new Error(`creating the user ${login}: ${r.status()} ${await r.text()}`);
  }
  return (await r.json()).id;
}

/** A browser context signed in as `login` (basic auth on every request, the page's own too), with one page. */
export async function signedInAs(browser: Browser, baseURL: string | undefined, login: string, password: string) {
  const context = await browser.newContext({
    baseURL,
    extraHTTPHeaders: { Authorization: basic(login, password) },
  });
  return { context, page: await context.newPage() };
}

/** A service account of `role` with one token: its Authorization header. `drop()` deletes it (call it in `finally`). */
export async function createServiceAccount(name: string, role: 'Admin' | 'Editor' | 'Viewer') {
  const id = (await grafana('POST', '/api/serviceaccounts', { name, role })).id as number;
  const drop = () => grafana('DELETE', `/api/serviceaccounts/${id}`).catch(() => undefined);
  try {
    const token = await grafana('POST', `/api/serviceaccounts/${id}/tokens`, { name: `${name}-token` });
    return { id, auth: `Bearer ${token.key}`, drop };
  } catch (e) {
    await drop();
    throw e;
  }
}
