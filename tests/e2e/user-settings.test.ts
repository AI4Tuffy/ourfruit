import {test, expect} from '@playwright/test';
import {loginUser, apiCreateUser, randomString} from './utils.ts';

test('update profile biography', async ({page, request}) => {
  const username = `e2e-settings-${randomString(8)}`;
  const bio = `e2e-bio-${randomString(8)}`;
  await apiCreateUser(request, username);
  await loginUser(page, username);
  await page.setViewportSize({width: 360, height: 780});
  await page.goto('/user/settings');
  const appearance = page.getByRole('link', {name: 'Appearance', exact: true, includeHidden: true});
  await expect(appearance).toBeHidden();
  await page.getByText('User Settings', {exact: true}).click();
  await expect(appearance).toBeVisible();
  await page.getByLabel('Biography').fill(bio);
  await page.getByRole('button', {name: 'Update Profile'}).click();
  await expect(page.getByText('Your profile has been updated.', {exact: true})).toBeVisible();
  await expect(page.getByLabel('Biography')).toHaveText(bio);
  await page.getByLabel('Biography').fill('');
  await page.getByRole('button', {name: 'Update Profile'}).click();
  await expect(page.getByText('Your profile has been updated.', {exact: true})).toBeVisible();
  await expect(page.getByLabel('Biography')).toHaveText('');
});
