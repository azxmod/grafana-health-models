import type { APIRequestContext } from '@playwright/test';
import pluginJson from '../../src/plugin.json';

const resources = `/api/plugins/${pluginJson.id}/resources`;

/**
 * Makes `teamId` the owner of `model` with its notifications on, and answers the function that puts the owner and the
 * notifications back as they were. Call it before the `try`, the function in the `finally`; if the setting itself fails
 * it puts back what it changed and throws.
 */
export async function takeOwner(request: APIRequestContext, model: string, teamId: string) {
  const modelURL = `${resources}/model?id=${encodeURIComponent(model)}`;
  const ownerURL = `${resources}/model/owner?id=${encodeURIComponent(model)}`;
  const before = await (await request.get(modelURL)).json();
  const restore = async () => {
    await request.post(ownerURL, {
      data: before.owner ? { action: 'set', team: before.owner } : { action: 'release' },
    });
    await request.put(modelURL, { data: { notifications: before.settings?.notifications ?? true } });
  };
  try {
    const set = await request.post(ownerURL, { data: { action: 'set', team: teamId } });
    if (!set.ok()) {
      throw new Error(`setting the owner of ${model}: ${set.status()} ${await set.text()}`);
    }
    const on = await request.put(modelURL, { data: { notifications: true } });
    if (!on.ok()) {
      throw new Error(`switching notifications on for ${model}: ${on.status()} ${await on.text()}`);
    }
  } catch (e) {
    await restore();
    throw e;
  }
  return restore;
}
