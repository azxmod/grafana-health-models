import { test, expect, sharedState } from './fixtures';
import { runId } from './helpers/ids';
import pluginJson from '../src/plugin.json';

// Add, edit, download and delete a custom model from the Models page and the model page's Definition box (Grafana
// Admins). The text is uploaded through the drawer's file input (what a user does with a file); the model is deleted
// at the end, through the page and again through the API in the `finally`. Adds a model to the list other specs read:
// runs alone among the files that change shared state.
sharedState();

const resource = (name: string) => `/api/plugins/${pluginJson.id}/resources/custom-models/${name}`;

const yamlOf = (
  name: string,
  operator = 'GreaterThan',
  display = 'Walk'
) => `apiVersion: healthmodels.azxmod.github.io/v1
kind: HealthModel
name: ${name}
entities:
  - name: ${name}
  - name: walk
    displayName: ${display}
    healthObjective: 99
    signals:
      - name: value
        datasource: { type: grafana-testdata-datasource, uid: testdata }
        query: { scenarioId: random_walk }
        evaluationRules:
          unhealthyRule: { operator: ${operator}, threshold: 95 }
relationships:
  - { parent: ${name}, child: walk }
`;

const file = (name: string, text: string) => ({
  name: `${name}.yaml`,
  mimeType: 'application/yaml',
  buffer: Buffer.from(text),
});

test('add a model with an error, fix it, edit it, download it and delete it', async ({ gotoPage, page }) => {
  test.setTimeout(180000);
  const name = `e2e-def-${runId('d')}`;
  try {
    await gotoPage('/models');
    await expect(page.getByRole('radio', { name: 'All' })).toBeChecked();
    await page.getByTestId('add-model').click();
    const drawer = page.getByRole('dialog');
    const upload = drawer.getByTestId('model-definition-file');

    // An unknown operator: the parser's error with its line, nothing stored
    await upload.setInputFiles(file(name, yamlOf(name, 'Above')));
    await expect(drawer.getByText('Unsaved changes')).toBeVisible();
    await drawer.getByRole('button', { name: 'Save' }).click();
    const errors = drawer.getByTestId('model-definition-errors');
    await expect(errors).toContainText(`${name}.yaml:`);
    await expect(errors).toContainText("isn't one of GreaterThan");
    expect((await page.request.get(resource(name))).status()).toBe(404);

    // Fixed: stored, the drawer closes and the list shows it
    await upload.setInputFiles(file(name, yamlOf(name)));
    await drawer.getByRole('button', { name: 'Save' }).click();
    await expect(page.getByText('Saved; it shows in the list within a few seconds')).toBeVisible();
    await expect(page.getByRole('dialog')).toHaveCount(0);
    // Saving from Commitments switches the page to All, where a model without a commitment is listed
    await expect(page.getByRole('radio', { name: 'All' })).toBeChecked();
    const row = page
      .getByTestId('model-row')
      .filter({ has: page.getByTestId('row-name').getByText(name, { exact: true }) });
    await expect(row).toBeVisible({ timeout: 40000 });

    // The model page: the Definition box, Edit saves a change
    await gotoPage(`/models/custom%2F${name}?tab=settings`);
    const box = page.locator('section').filter({ has: page.getByRole('heading', { name: 'Definition', exact: true }) });
    await expect(box.getByRole('button', { name: 'Edit' })).toBeVisible({ timeout: 40000 });
    await box.getByRole('button', { name: 'Edit' }).click();
    const edit = page.getByRole('dialog');
    await expect(edit.getByRole('heading', { name: `Edit ${name}` })).toBeVisible();
    await edit
      .getByTestId('model-definition-file')
      .setInputFiles(file(name, yamlOf(name, 'GreaterThan', 'Walk changed')));
    await edit.getByRole('button', { name: 'Save' }).click();
    await expect(page.getByRole('dialog')).toHaveCount(0);
    const stored = await (await page.request.get(resource(name))).json();
    expect(JSON.stringify(stored)).toContain('Walk changed');

    // Download YAML: the file has the model's name
    const [download] = await Promise.all([
      page.waitForEvent('download', { timeout: 15000 }),
      box.getByRole('button', { name: 'Download YAML' }).click(),
    ]);
    expect(download.suggestedFilename()).toBe(`${name}.yaml`);
    const text = Buffer.concat(await readAll(await download.createReadStream())).toString();
    expect(text).toContain(`name: ${name}`);
    expect(text).toContain('displayName: Walk changed');

    // Delete asks first, then the model is gone and the Models list is open
    await box.getByRole('button', { name: 'Delete' }).click();
    await page.getByRole('dialog').getByRole('button', { name: 'Delete' }).click();
    await expect(page).toHaveURL(/\/a\/azxmod-healthmodels-app\/models$/);
    expect((await page.request.get(resource(name))).status()).toBe(404);
  } finally {
    await page.request.delete(resource(name), { timeout: 10000 }).catch(() => undefined);
  }
});

test('a folder model offers its file only, and its name is refused', async ({ gotoPage, page }) => {
  await gotoPage('/models/custom%2Ftestdata-demo?tab=settings');
  const box = page.locator('section').filter({ has: page.getByRole('heading', { name: 'Definition', exact: true }) });
  await expect(box.getByText('Defined in the file')).toBeVisible({ timeout: 30000 });
  await expect(box.getByRole('button', { name: 'Download YAML' })).toBeVisible();
  await expect(box.getByRole('button', { name: 'Edit' })).toHaveCount(0);
  await expect(box.getByRole('button', { name: 'Delete' })).toHaveCount(0);

  await gotoPage('/models');
  await page.getByTestId('add-model').click();
  const drawer = page.getByRole('dialog');
  await drawer.getByTestId('model-definition-file').setInputFiles(file('testdata-demo', yamlOf('testdata-demo')));
  await drawer.getByRole('button', { name: 'Save' }).click();
  await expect(drawer.getByTestId('model-definition-error')).toContainText('defined by the file');
  // The API says the same
  const put = await page.request.put(resource('testdata-demo'), {
    headers: { 'Content-Type': 'application/yaml' },
    data: yamlOf('testdata-demo'),
  });
  expect(put.status()).toBe(423);
});

async function readAll(stream: NodeJS.ReadableStream): Promise<Buffer[]> {
  const chunks: Buffer[] = [];
  for await (const c of stream) {
    chunks.push(Buffer.from(c));
  }
  return chunks;
}
