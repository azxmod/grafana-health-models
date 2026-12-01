import { test, expect, sharedState } from './fixtures';
import { stamp } from './helpers/ids';
import { createServiceAccount, grafana, grafanaURL } from './helpers/users';
import pluginJson from '../src/plugin.json';

// A model that another model nests is found by its own name through the settings API, not by the picker's label
// ("shared-checks · in 3 models"). shared-checks is nested by the three sites of shared-nesting. It changes a model's
// settings, which other specs read, so it holds the shared state; the model's notifications are put back.
sharedState();

const run = stamp();
const resources = `/api/plugins/${pluginJson.id}/resources`;

test('a nested model is found by its name through the settings API', async () => {
  const sa = await createServiceAccount(`e2e-nested-${run}`, 'Admin');
  const id = 'custom/shared-checks';
  const call = (method: string, body?: object) =>
    fetch(`${grafanaURL}${resources}/settings/models/shared-checks?source=custom`, {
      method,
      headers: { Authorization: sa.auth, 'Content-Type': 'application/json' },
      body: body && JSON.stringify(body),
    });
  const before = (await grafana('GET', `${resources}/model?id=${encodeURIComponent(id)}`)) as {
    settings: { notifications?: boolean };
  };
  try {
    const put = await call('PUT', { notifications: true });
    expect(put.status, await put.text()).toBe(200);
    const got = await call('GET');
    expect(got.status).toBe(200);
    expect(await got.json()).toEqual({ notifications: true });
    // The label is not a name
    const label = await fetch(
      `${grafanaURL}${resources}/settings/models/${encodeURIComponent('shared-checks · in 3 models')}?source=custom`,
      { method: 'PUT', headers: { Authorization: sa.auth, 'Content-Type': 'application/json' }, body: '{}' }
    );
    expect(label.status).toBe(404);
  } finally {
    await call('DELETE');
    await grafana('PUT', `${resources}/model?id=${encodeURIComponent(id)}`, {
      notifications: before.settings.notifications ?? true,
    });
    await sa.drop();
  }
});
