import { Page } from '@playwright/test';

/**
 * Flips the Post alert cards switch, so the Notifications box has an unsaved change whatever another spec left the
 * setting at.
 */
export async function flipPostCards(scope: Pick<Page, 'getByRole'>) {
  await scope.getByRole('switch', { name: 'Post alert cards' }).dispatchEvent('click');
}
