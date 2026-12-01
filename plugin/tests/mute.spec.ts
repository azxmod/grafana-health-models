import { createHash } from 'crypto';
import { test, expect } from './fixtures';
import pluginJson from '../src/plugin.json';

// The card key in a card's Mute link: the first 16 bytes of the SHA-256 of its team's group (pkg/engine/notify/card MuteKey,
// TeamGroup)
const muteKey = (group: string) => createHash('sha256').update(group).digest('hex').slice(0, 32);

// Read-only: muting would redraw a real card in its channel. The Application team's card of the custom model's Checkout
// (stack/models/custom/online-shop.yaml; the Application team owns it, scripts/dev/teams.sh); the Mute link lands in the alert drawer, or on the Mute page once it has recovered
test('the Mute link opens the alert drawer of the card, or the Mute page once it has recovered', async ({
  gotoPage,
  page,
}) => {
  const teams: Array<{ id: string; name: string }> = await (
    await page.request.get(`/api/plugins/${pluginJson.id}/resources/teams`)
  ).json();
  const team = teams.find((t) => t.name === 'Application team');
  test.skip(!team, 'no Application team (scripts/dev/teams.sh creates it)');
  const card = muteKey(`team:${team!.id}|custom/online-shop|checkout`);
  const known = await page.request.get(`/api/plugins/${pluginJson.id}/resources/mute?card=${card}`);
  test.skip(known.status() === 404, "no card of the Application team's Checkout yet (posted when it alerts)");

  await gotoPage(`/mute?card=${card}`);
  // An open card goes to its alert's drawer on the Alerts page, one that has recovered stays on the Mute page
  const open = await page.request.get(`/api/plugins/${pluginJson.id}/resources/handle?card=${card}`);
  if (open.ok()) {
    await expect(page).toHaveURL(new RegExp(`/alerts\\?handle=${card}&option=mute`));
    await expect(page.getByRole('dialog').getByText('Handle', { exact: true })).toBeVisible();
    return;
  }
  await expect(page).toHaveURL(new RegExp(`/mute\\?card=${card}`));
  const mute = page.getByRole('button', { name: /^Mute$/ });
  const unmute = page.getByRole('button', { name: /^Unmute$/ });
  await expect(mute.or(unmute)).toBeVisible();
});
