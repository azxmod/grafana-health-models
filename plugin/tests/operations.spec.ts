import { test, expect } from './fixtures';

test('the Configuration page has the plugin settings only', async ({ appConfigPage, page }) => {
  await expect(page.getByRole('tab', { name: 'Teams' })).toBeVisible();
  await expect(page.getByText('Default health model')).toHaveCount(0);
  await expect(page.getByRole('tab', { name: 'Azure Monitor' })).toHaveCount(0);
});
