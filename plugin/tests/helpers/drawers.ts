import { expect, type Page } from '@playwright/test';

// Readiness signals of the drawers and the leave guard, in place of fixed sleeps.

/** Waits until an open drawer takes outside clicks and Esc (DrawerClickThrough's marker has `data-outside-ready`). */
export async function drawerListening(page: Page) {
  await expect(page.locator('[data-drawer-click-through][data-outside-ready]')).toBeAttached();
}

/** Waits until the page asks before it is left with unsaved changes (useLeaveGuard has blocked navigation). */
export async function leaveGuardArmed(page: Page) {
  await expect(page.locator('[data-testid="leave-guard"][data-armed]')).toBeAttached();
}
