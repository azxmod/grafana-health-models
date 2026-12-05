import type { PlaywrightWorkerArgs } from '@playwright/test';
import { test, expect } from './fixtures';
import { runId } from './helpers/ids';
import { createUser } from './helpers/users';
import pluginJson from '../src/plugin.json';

// Who may call the plugin's POST resources: notify takes an org Admin or the app's own service account only, JSON
// resources answer 415 to what a form on another site could send, and the form resources need the header Grafana's
// frontend adds. The Viewer is made for the test and deleted after it.
const run = runId();
const login = `e2e-viewer-${run}`;
const resources = `/api/plugins/${pluginJson.id}/resources`;
const basic = (u: string, p: string) => `Basic ${Buffer.from(`${u}:${p}`).toString('base64')}`;

let userId = 0;
test.beforeAll(async ({ playwright, baseURL }) => {
  const api = await playwright.request.newContext({
    baseURL,
    extraHTTPHeaders: { Authorization: basic('admin', 'admin') },
  });
  userId = await createUser(api, login, `${login}-pw`);
  await api.dispose();
});
test.afterAll(async ({ playwright, baseURL }) => {
  const api = await playwright.request.newContext({
    baseURL,
    extraHTTPHeaders: { Authorization: basic('admin', 'admin') },
  });
  if (userId) {
    await api.delete(`/api/admin/users/${userId}`).catch(() => undefined);
  }
  await api.dispose();
});

async function as(playwright: PlaywrightWorkerArgs['playwright'], baseURL: string | undefined, auth: string) {
  return playwright.request.newContext({ baseURL, extraHTTPHeaders: { Authorization: auth } });
}

test('notify refuses a Viewer and accepts an Admin', async ({ playwright, baseURL }) => {
  const body = { status: 'resolved', alerts: [] };
  const viewer = await as(playwright, baseURL, basic(login, `${login}-pw`));
  expect((await viewer.post(`${resources}/notify`, { data: body })).status()).toBe(403);
  await viewer.dispose();
  const admin = await as(playwright, baseURL, basic('admin', 'admin'));
  expect((await admin.post(`${resources}/notify`, { data: body })).status()).toBe(204);
  await admin.dispose();
});

test('the alert webhook signs in with a token, not a password', async ({ playwright, baseURL }) => {
  const admin = await as(playwright, baseURL, basic('admin', 'admin'));
  const r = await admin.get('/api/v1/provisioning/contact-points?name=AzX%20Health%20Models%20cards');
  const [cp] = await r.json();
  expect(cp.type).toBe('webhook');
  expect(cp.settings.authorization_scheme).toBe('Bearer');
  expect(cp.settings.authorization_credentials).toBeTruthy();
  expect(cp.settings.password).toBeUndefined();
  expect(cp.settings.username).toBeUndefined();
  expect(cp.settings.url).toContain(`/api/plugins/${pluginJson.id}/resources/notify`);
  await admin.dispose();
});

test('a POST that a form on another site could send is refused', async ({ playwright, baseURL }) => {
  const admin = await as(playwright, baseURL, basic('admin', 'admin'));
  // Not JSON: 415
  const text = await admin.post(`${resources}/notify`, { headers: { 'Content-Type': 'text/plain' }, data: '{}' });
  expect(text.status()).toBe(415);
  const form = await admin.post(`${resources}/model/owner?id=x`, {
    headers: { 'Content-Type': 'application/x-www-form-urlencoded' },
    data: 'action=release',
  });
  expect(form.status()).toBe(415);
  // The form resources need the frontend's header
  const mute = (headers: Record<string, string>) =>
    admin.post(`${resources}/mute`, {
      headers: { 'Content-Type': 'application/x-www-form-urlencoded', ...headers },
      data: 'card=none&action=mute&for=1h',
    });
  expect((await mute({})).status()).toBe(403);
  // With the header the request reaches the resource, which doesn't know the card
  expect((await mute({ 'X-Grafana-Org-Id': '1' })).status()).toBe(404);
  await admin.dispose();
});
