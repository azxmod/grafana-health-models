import { closeSync, mkdirSync, openSync, readFileSync, rmSync, writeSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import type { Page } from '@playwright/test';
import { AppConfigPage, AppPage, expect, test as base } from '@grafana/plugin-e2e';
import pluginJson from '../src/plugin.json';
import { stamp } from './helpers/ids';
import { basic, grafana, grafanaURL } from './helpers/users';

const storageURL = '/apis/userstorage.grafana.app/v0alpha1/namespaces/default/user-storage';

type WorkerFixture = {
  /** The Authorization header of the worker's own user. */
  workerAuth: string;
};

type AppTestFixture = {
  viewerState: void;
  appConfigPage: AppConfigPage;
  gotoPage: (path?: string) => Promise<AppPage>;
};

/**
 * Chooses a value of the Team filter and waits until it is stored: the page saves it without waiting, so a page change
 * right after the click could cancel the save and the choice would be lost.
 */
/** Opens the filter row's Filters panel (Type, State, Severity, Model, Entity), unless it is open. */
export async function openFilters(page: Page) {
  const panel = page.getByTestId('filters-panel');
  if (!(await panel.isVisible())) {
    await page.getByRole('button', { name: /^Filters/ }).click();
  }
  await expect(panel).toBeVisible();
}

export async function pickTeam(page: Page, name: string) {
  const saved = page.waitForResponse(
    (r) => r.url().includes('/user-storage') && ['POST', 'PUT', 'PATCH'].includes(r.request().method())
  );
  await page.getByRole('combobox', { name: 'Team', exact: true }).click();
  // The list scrolls: type the name so the option is the one on show
  await page.keyboard.press('ControlOrMeta+a');
  await page.keyboard.type(name);
  await page.getByRole('option', { name, exact: true }).click();
  expect((await saved).ok()).toBeTruthy();
}

/**
 * A Grafana team of the spec's own, once the app lists it (it reads Grafana's teams at most every 30 s), with `members`
 * new Viewer users in it (their logins and Authorization headers). drop() deletes the team and the users.
 */
export async function makeTeam(name: string, members: string[] = []) {
  const team = (await grafana('POST', '/api/teams', { name })).teamId as number;
  const users: Array<{ id: number; login: string; auth: string }> = [];
  for (const login of members) {
    const password = `e2e-${login}-Pass1`;
    const id = (
      await grafana('POST', '/api/admin/users', { name: login, login, email: `${login}@example.com`, password })
    ).id;
    await grafana('POST', `/api/teams/${team}/members`, { userId: id });
    users.push({ id, login, auth: basic(login, password) });
  }
  const deadline = Date.now() + 60_000;
  for (;;) {
    const list = (await grafana('GET', `/api/plugins/${pluginJson.id}/resources/teams`)) as Array<{ name: string }>;
    if (list.some((t) => t.name === name)) {
      break;
    }
    if (Date.now() > deadline) {
      throw new Error(`the app does not list the team ${name}`);
    }
    await new Promise((r) => setTimeout(r, 2000));
  }
  return {
    id: String(team),
    name,
    users,
    drop: async () => {
      await grafana('DELETE', `/api/teams/${team}`).catch(() => undefined);
      for (const u of users) {
        await grafana('DELETE', `/api/admin/users/${u.id}`).catch(() => undefined);
      }
    },
  };
}

/**
 * The files that change what other files read or save (the models' owners and settings, the catalogs, the plugin's
 * settings, the maintenance windows) take a lock on the Grafana for the length of the file, so two of them never run at
 * once; the other files run in parallel with them. Call it once at the top of such a file.
 */
export function sharedState() {
  const dir = join(tmpdir(), `azxmod-e2e-${new URL(grafanaURL).port || '80'}.lock`);
  const alive = (pid: number) => {
    try {
      process.kill(pid, 0);
      return true;
    } catch {
      return false;
    }
  };
  test.beforeAll(async () => {
    test.setTimeout(15 * 60_000);
    for (;;) {
      try {
        mkdirSync(dir);
        const fd = openSync(join(dir, 'pid'), 'w');
        writeSync(fd, String(process.pid));
        closeSync(fd);
        return;
      } catch {
        // Held: by a worker that is gone (its pid), or wait
        try {
          if (!alive(Number(readFileSync(join(dir, 'pid'), 'utf8')))) {
            rmSync(dir, { recursive: true, force: true });
            continue;
          }
        } catch {
          // The holder is between mkdir and its pid file
        }
        await new Promise((r) => setTimeout(r, 500));
      }
    }
  });
  test.afterAll(() => {
    rmSync(dir, { recursive: true, force: true });
  });
}

export const test = base.extend<AppTestFixture, WorkerFixture>({
  // Each worker is its own Grafana user (a Grafana Admin and an org Admin, its login starts with admin so that "changed
  // by admin" reads the same), made through the admin API and deleted when the worker ends: what the user storage keeps
  // (the Team filter, the favorites, the default model) is the worker's own.
  workerAuth: [
    async ({}, use, workerInfo) => {
      const login = `admin-e2e-w${workerInfo.workerIndex}-${stamp()}`;
      const password = `e2e-${login}-Pass1`;
      const id = (
        await grafana('POST', '/api/admin/users', { name: login, login, email: `${login}@example.com`, password })
      ).id;
      await grafana('PUT', `/api/admin/users/${id}/permissions`, { isGrafanaAdmin: true });
      await grafana('PATCH', `/api/org/users/${id}`, { role: 'Admin' });
      await use(basic(login, password));
      await grafana('DELETE', `/api/admin/users/${id}`);
    },
    { scope: 'worker' },
  ],
  extraHTTPHeaders: async ({ workerAuth }, use) => {
    await use({ Authorization: workerAuth });
  },

  // Every test starts with the same viewer state: the admin's choices kept in Grafana's user storage for the plugin
  // (the Team filter, the favorites, the default model) are reset, so what a spec chose does not reach the next one.
  // A viewer with nothing stored (a fresh Grafana) already has these defaults.
  viewerState: [
    async ({ page }, use) => {
      const uid = (await (await page.request.get('/api/user')).json()).uid;
      const url = `${storageURL}/${pluginJson.id}:${uid}`;
      if ((await page.request.get(url)).ok()) {
        const reset = await page.request.patch(url, {
          headers: { 'Content-Type': 'application/merge-patch+json' },
          data: {
            spec: {
              data: { healthTeamFilter: 'all', healthTenantFilter: '', defaultModel: null, favoriteModels: null },
            },
          },
        });
        if (!reset.ok()) {
          throw new Error(`resetting the viewer's stored choices: ${reset.status()} ${await reset.text()}`);
        }
      }
      await use();
    },
    { auto: true },
  ],
  appConfigPage: async ({ gotoAppConfigPage }, use) => {
    const configPage = await gotoAppConfigPage({
      pluginId: pluginJson.id,
    });
    await use(configPage);
  },
  gotoPage: async ({ gotoAppPage }, use) => {
    await use((path) =>
      gotoAppPage({
        path,
        pluginId: pluginJson.id,
      })
    );
  },
});

export { expect } from '@grafana/plugin-e2e';

type Frame = { schema: { fields: Array<{ name: string }> }; data: { values: unknown[][] } };

/** Rewrites the Tenant column of every modelStatus answer: `tenantOf(model name, tenant it has)` gives the tenant. */
export async function pinTenants(page: Page, tenantOf: (model: string, was: string) => string) {
  await page.route('**/api/ds/query', async (route) => {
    const response = await route.fetch();
    const body = await response.json();
    for (const result of Object.values<{ frames?: Frame[] }>(body.results ?? {})) {
      for (const f of result.frames ?? []) {
        const col = f.schema.fields.findIndex((x) => x.name === 'Tenant');
        const model = f.schema.fields.findIndex((x) => x.name === 'Model');
        if (col >= 0 && model >= 0) {
          f.data.values[col] = f.data.values[col].map((v, i) => tenantOf(String(f.data.values[model][i]), String(v)));
        }
      }
    }
    await route.fulfill({ response, json: body });
  });
}
