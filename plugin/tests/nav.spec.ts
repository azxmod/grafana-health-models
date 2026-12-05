import { test, expect } from './fixtures';

// Every page has the app's title and Grafana's page tabs under it (Commitments, Models, Alerts, Maintenance), the toolbar (Dashboard, Settings, Refresh where the page has data) and its views as a
// segmented control at the left of the content row. Settings (with its own tabs) and Diagnostics are the menu entries under the app.

const pages = [
  { path: '', tab: 'Commitments', views: [], refresh: true },
  { path: 'models', tab: 'Models', views: ['All', 'Favorites'], refresh: true },
  { path: 'alerts', tab: 'Alerts', views: ['Firing', 'History', 'Open cards'], refresh: true },
  { path: 'maintenance', tab: 'Maintenance', views: ['Scheduled', 'Past'], refresh: true },
];

for (const p of pages) {
  test(`${p.tab} has the page tabs with itself active, the toolbar and its views`, async ({ gotoPage, page }) => {
    await gotoPage(p.path ? `/${p.path}` : '');
    await expect(page.getByRole('heading', { level: 1, name: 'AzX Health Models', exact: true })).toBeVisible();
    const tabs = page.getByRole('tab').filter({ hasText: /^(Commitments|Models|Alerts|Maintenance)/ });
    await expect(tabs).toHaveCount(4);
    await expect(page.getByRole('tab', { name: p.tab, selected: true })).toBeVisible();
    await expect(page.getByRole('tab', { name: 'Teams' })).toHaveCount(0);
    // The toolbar is the same on every page
    await expect(page.getByRole('button', { name: /^(Dashboard|Opens the Health model dashboard)$/ })).toBeVisible();
    await expect(page.getByRole('button', { name: 'Settings', exact: true })).toBeVisible();
    if (p.refresh) {
      await expect(page.getByRole('button', { name: 'Refresh' }).first()).toBeVisible();
    }
    // The views: a segmented control, the first on
    const group = page.getByRole('radiogroup', { name: 'View' });
    if (p.views.length) {
      await expect(group.getByRole('radio')).toHaveCount(p.views.length);
      await expect(group.getByRole('radio').first()).toBeChecked();
    } else {
      await expect(group).toHaveCount(0);
    }
  });
}

test('the page tabs open the pages, and Settings is a button; Settings and Diagnostics are the menu entries under the app', async ({
  gotoPage,
  page,
}) => {
  await gotoPage('');
  await page.getByRole('tab', { name: 'Maintenance' }).click();
  await expect(page).toHaveURL(/\/a\/azxmod-healthmodels-app\/maintenance$/);
  await page.getByRole('radio', { name: 'Past' }).click({ force: true });
  await expect(page).toHaveURL(/maintenance\?tab=past$/);
  await expect(page.getByRole('radio', { name: 'Past' })).toBeChecked();
  await page.getByRole('button', { name: 'Settings', exact: true }).click();
  await expect(page).toHaveURL(/\/a\/azxmod-healthmodels-app\/settings$/);
  // The menu: the app with Settings and Diagnostics as its entries
  const menu = page.getByTestId('data-testid navigation mega-menu');
  await expect(menu.getByRole('link', { name: 'Settings', exact: true })).toBeVisible();
  await expect(menu.getByRole('link', { name: 'Diagnostics', exact: true })).toBeVisible();
  for (const other of ['Models', 'Alerts', 'Maintenance', 'Teams']) {
    await expect(menu.getByRole('link', { name: other, exact: true })).toHaveCount(0);
  }
});

test('Settings has its own header with the cog and the tabs Teams, Tenants and Resource types, and no page tabs', async ({
  gotoPage,
  page,
}) => {
  await gotoPage('/settings');
  await expect(page.getByRole('heading', { level: 1, name: 'Settings', exact: true })).toBeVisible();
  await expect(page.getByRole('tab')).toHaveText(['Teams', 'Tenants', 'Resource types']);
  await expect(page.getByRole('tab', { name: 'Teams', selected: true })).toBeVisible();
  await expect(page.getByRole('tab', { name: 'Commitments' })).toHaveCount(0);
  await page.getByRole('tab', { name: 'Resource types' }).click();
  await expect(page).toHaveURL(/settings\?tab=resource-types$/);
  await expect(page.getByRole('tab', { name: 'Resource types', selected: true })).toBeVisible();
});

test('Diagnostics has its own header with the icon and the name and the tabs Diagnostics and Rendering, no page tabs', async ({
  gotoPage,
  page,
}) => {
  await gotoPage('/diagnostics');
  await expect(page.getByRole('heading', { level: 1, name: 'Diagnostics', exact: true })).toBeVisible();
  await expect(page.getByRole('tab')).toHaveText(['Diagnostics', 'Rendering']);
  await expect(page.getByRole('tab', { name: 'Diagnostics', selected: true })).toBeVisible();
  await page.getByRole('tab', { name: 'Rendering' }).click();
  await expect(page).toHaveURL(/diagnostics\?tab=rendering$/);
  await expect(page.getByRole('tab', { name: 'Rendering', selected: true })).toBeVisible();
});

test('the pages a card opens have the title and the toolbar, and no page is active', async ({ gotoPage, page }) => {
  await gotoPage('/resolve');
  await expect(page.getByRole('heading', { level: 1, name: 'AzX Health Models', exact: true })).toBeVisible();
  await expect(page.getByRole('tab', { selected: true })).toHaveCount(0);
});

// The frame is the same on every app page: the title sits at the same place and size, and the pages with tabs have the tab
// row, the filter row and the first list row at the same place; the pages without (the app's own page, the pages a card
// opens) have the filter row where each other has it, so the content does not jump between pages
test('every app page has the same frame', async ({ gotoPage, page }) => {
  test.setTimeout(180000);
  await page.setViewportSize({ width: 1400, height: 900 });
  const all = [
    { path: '', name: 'Commitments', tabs: true, list: true },
    { path: '/models', name: 'Models', tabs: true, list: true },
    { path: '/alerts', name: 'Alerts', tabs: true },
    { path: '/maintenance', name: 'Maintenance', tabs: true },
    { path: '/settings', name: 'Settings', tabs: true, list: true },
    { path: '/settings?tab=resource-types', name: 'Settings types', tabs: true },
    { path: '/diagnostics', name: 'Diagnostics', tabs: true },
    { path: '/mute', name: 'Mute', tabs: false },
    { path: '/resolve', name: 'Resolve', tabs: false },
    { path: '/acknowledge', name: 'Acknowledge', tabs: false },
  ];
  type Box = { x: number; y: number; width: number; height: number };
  const measured: Record<string, Record<string, Box | null>> = {};
  // A page with a notice above its content is lower by the notice: its y below the header is not compared
  const notices: Record<string, number> = {};
  const headerless = new Set<string>();
  const rows = page.locator('[data-testid="model-row"], [data-testid="team-row"]');
  for (const p of all) {
    await gotoPage(p.path);
    await expect(page.getByTestId('box-header').or(page.locator('[data-app-box]')).first()).toBeVisible();
    // The first list row where the page has a list, once it is read (the other pages have none to wait for)
    if (p.list) {
      await rows
        .first()
        .waitFor({ timeout: 15000 })
        .catch(() => undefined);
    }
    const at = async (loc: ReturnType<typeof page.locator>): Promise<Box | null> =>
      (await loc.count()) ? await loc.first().boundingBox() : null;
    if (!(await page.getByTestId('box-header').count())) {
      headerless.add(p.name);
    }
    notices[p.name] = await page.locator('main').getByRole('alert').count();
    measured[p.name] = {
      title: await at(page.getByRole('heading', { level: 1 })),
      tabs: await at(page.getByRole('tablist').first()),
      // Settings' Teams and Tenants have no filters, so no header row: the box stands for it
      header: await at(headerless.has(p.name) ? page.locator('[data-app-box]') : page.getByTestId('box-header')),
      row: await at(rows),
    };
  }
  const text = (b: Box | null) =>
    b ? `${Math.round(b.x)},${Math.round(b.y)} ${Math.round(b.width)}x${Math.round(b.height)}` : '-';
  // eslint-disable-next-line no-console
  console.table(
    Object.fromEntries(
      Object.entries(measured).map(([n, m]) => [n, Object.fromEntries(Object.entries(m).map(([k, b]) => [k, text(b)]))])
    )
  );
  const near = (a: Box, b: Box, keys: Array<keyof Box>, what: string) => {
    for (const k of keys) {
      expect(Math.abs(a[k] - b[k]), `${what} ${k}`).toBeLessThanOrEqual(1);
    }
  };
  // An icon and the logo differ in width, so the title text is compared by y
  const refTitle = measured['Models'].title!;
  const settings = ['Settings', 'Settings types', 'Diagnostics'];
  const tabbed = ['Commitments', 'Models', 'Alerts', 'Maintenance'];
  const plain = ['Mute', 'Resolve', 'Acknowledge'];
  for (const [name, m] of Object.entries(measured)) {
    expect(m.title, `${name} title`).not.toBeNull();
    if (!settings.includes(name)) {
      near(m.title!, refTitle, ['y'], `${name} title`);
    }
    expect(m.header, `${name} header`).not.toBeNull();
  }
  // Diagnostics has Settings' header and its own tabs: its box sits where Settings' box does, under the tab row
  const noNotice = (names: string[]) => names.filter((n) => !notices[n]);
  for (const group of [noNotice(tabbed), noNotice(settings), noNotice(plain)]) {
    const ref = measured[group[0]];
    for (const name of group) {
      const m = measured[name];
      // Alerts has more filters than fit beside its view switch: its header is two rows, so its height and what is below it differ
      const wraps = name === 'Alerts';
      // A page without a header row (Settings' Teams) is its box: no height, and its first row is higher
      const bare = headerless.has(name) !== headerless.has(group[0]);
      near(
        m.header!,
        ref.header!,
        wraps || bare ? ['x', 'y', 'width'] : ['x', 'y', 'width', 'height'],
        `${name} header`
      );
      if (m.tabs && ref.tabs) {
        near(m.tabs, ref.tabs, ['x', 'y', 'width', 'height'], `${name} tabs`);
      }
      if (m.row && ref.row) {
        near(m.row, ref.row, wraps || bare ? ['x', 'width'] : ['x', 'y', 'width'], `${name} row`);
      }
    }
  }
  // The tab bar's line runs the page's full width, as Grafana's own page tabs do
  for (const name of [...tabbed, ...settings]) {
    expect(measured[name].tabs, `${name} tabs`).not.toBeNull();
    near(measured[name].tabs!, measured[name].header!, ['x', 'width'], `${name} tab bar width`);
  }
});

// The model rows keep their columns where they are when the viewer switches between the lists: every column header and
// the star's place (the end of the strip) sit at the same x on the overview, Models (All) and Models (Favorites, whose rows also have Default)
test('the model list has the same columns on Commitments, Models and Favorites', async ({ gotoPage, page }) => {
  test.setTimeout(120000);
  await page.setViewportSize({ width: 1400, height: 900 });
  const columns = async () => {
    const header = page.getByTestId('model-list-header');
    await expect(header).toBeVisible();
    await expect(page.getByTestId('model-row').first()).toBeVisible();
    const out: Record<string, number> = {};
    for (const cell of await header.locator('[data-col]').all()) {
      out[(await cell.getAttribute('data-col'))!] = (await cell.boundingBox())!.x;
    }
    return out;
  };
  const near = (a: Record<string, number>, b: Record<string, number>, what: string) => {
    expect(Object.keys(b), what).toEqual(Object.keys(a));
    for (const k of Object.keys(a)) {
      expect(Math.abs(a[k] - b[k]), `${what} ${k}`).toBeLessThanOrEqual(1);
    }
  };
  await gotoPage('');
  const commitments = await columns();
  await gotoPage('/models');
  const models = await columns();
  near(commitments, models, 'Models vs Commitments');
  const star = page.getByRole('button', { name: 'Add to Favorites' }).first();
  await star.click();
  try {
    await page.getByRole('radio', { name: 'Favorites' }).dispatchEvent('click');
    await expect(page.getByRole('button', { name: 'Make default' }).first()).toBeVisible();
    near(commitments, await columns(), 'Favorites vs Commitments');
  } finally {
    await page
      .getByRole('button', { name: /remove from Favorites/ })
      .first()
      .click();
  }
});

test('the Dashboard button opens the Health model dashboard', async ({ gotoPage, page }) => {
  await gotoPage('/models');
  await page.getByRole('button', { name: /^(Dashboard|Opens the Health model dashboard)$/ }).click();
  await expect(page).toHaveURL(/\/d\/azxmod-healthmodels-model/);
});
