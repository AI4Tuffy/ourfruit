import {createHmac} from 'node:crypto';
import {env} from 'node:process';
import {test, expect, type Page} from '@playwright/test';
import {apiCreateUser, loginUser, logout, randomString, signInWithPassword} from './utils.ts';

test('logo opens and closes the sidebar', async ({page}) => {
  await page.goto('/');
  const context = page.locator('#navbar .navbar-context');
  await expect(context).toHaveText('Home');
  await expect(context).toBeVisible();
  const search = page.getByRole('combobox', {name: 'Search papers, organizations and users'});
  await expect(search).toBeVisible();
  const main = page.getByRole('main');
  await expect(main.getByRole('link', {name: 'Create an account'})).toHaveAttribute('href', '/user/sign_up');
  await expect(main.getByRole('link', {name: 'Explore papers'})).toHaveAttribute('href', '/explore');
  const menu = page.getByRole('navigation', {name: 'Navigation Menu'});
  await expect(menu).toBeHidden();
  await page.getByRole('button', {name: 'Navigation Menu'}).click();
  await expect(menu.getByRole('link', {name: 'Home'})).toHaveAttribute('aria-current', 'page');
  const explore = menu.getByRole('link', {name: 'Explore'});
  await expect(explore).toHaveAttribute('href', '/explore');
  await expect(menu.getByRole('link', {name: /^(Papers|Users|Organizations|My papers)$/})).toHaveCount(0);
  await expect(menu.getByRole('link', {name: 'Sign In'})).toHaveAttribute('href', '/user/login');
  await page.getByRole('button', {name: 'Close Menu'}).click();
  await expect(menu).toBeHidden();
  await expect(context).toBeVisible();
  await page.setViewportSize({width: 768, height: 800});
  const navbar = page.locator('#navbar');
  const position = await navbar.getByRole('search').boundingBox();
  expect(position!.x + position!.width / 2).toBeCloseTo((await navbar.boundingBox())!.width / 2, 0);
  await page.getByRole('button', {name: 'Navigation Menu'}).click();
  await explore.click();
  await expect(page).toHaveURL(/\/explore$/);
  await expect(main.getByRole('link', {name: 'Trending', exact: true})).toHaveAttribute('aria-current', 'page');
  await expect(search).toBeVisible();
  expect(await navbar.getByRole('search').boundingBox()).toEqual(position);
  await page.getByRole('navigation', {name: 'Search type'}).getByRole('link', {name: 'Users'}).click();
  await expect(page).toHaveURL(/\/explore\/users$/);
  await expect(context).toHaveText('Explore');
  expect(await navbar.getByRole('search').boundingBox()).toEqual(position);
  await expect.poll(() => context.evaluate((el) => el.scrollWidth <= el.clientWidth)).toBe(true);
  await page.getByRole('button', {name: 'Navigation Menu'}).click();
  await expect(explore).toHaveAttribute('aria-current', 'page');
});

test('login form in tab order and logout', async ({page, browserName}) => {
  const tabKey = {chromium: 'Tab', firefox: 'Tab', webkit: 'Alt+Tab'}[browserName];
  await page.goto('/user/login');
  const username = page.getByLabel('Username or Email Address');
  await expect(username).toBeFocused();
  await username.fill(env.OURFRUIT_TEST_E2E_USER);
  const password = page.getByLabel('Password');
  const signIn = page.getByRole('button', {name: 'Sign In', exact: true});
  for (const element of [password, page.getByLabel('Remember This Device'), signIn, page.getByRole('link', {name: 'Forgot password?'})]) {
    await page.keyboard.press(tabKey);
    await expect(element).toBeFocused();
  }
  await password.fill(env.OURFRUIT_TEST_E2E_PASSWORD);
  await signIn.click();
  await expect(page.getByRole('link', {name: 'Sign In'})).toBeHidden();
  await expect(page).toHaveURL('/');
  await expect(page.getByRole('heading', {name: 'My papers'})).toBeVisible();
  await logout(page);
  await expect(page.getByRole('main').getByRole('link', {name: 'Create an account'})).toBeVisible();
});

function totpCode(secret: string, stepOffset: number) {
  const bits = Array.from(secret, (char) => 'ABCDEFGHIJKLMNOPQRSTUVWXYZ234567'.indexOf(char).toString(2).padStart(5, '0')).join('');
  const key = Buffer.from(bits.match(/.{8}/g)!.map((byte) => parseInt(byte, 2)));
  const counter = Buffer.alloc(8);
  counter.writeBigUInt64BE(BigInt(Math.floor(Date.now() / 30000) + stepOffset));
  const hmac = createHmac('sha1', key).update(counter).digest();
  return String((hmac.readUInt32BE(hmac[19] & 15) & 0x7fffffff) % 1000000).padStart(6, '0');
}

async function submitPasscode(page: Page, passcode: string) {
  await page.getByLabel('Passcode').fill(passcode);
  await page.getByRole('button', {name: 'Verify'}).click();
}

test('totp sign-in and attempt limit', async ({page, request}) => {
  const username = `e2e-totp-${randomString(8)}`;
  await apiCreateUser(request, username);
  await loginUser(page, username);
  await page.goto('/user/settings/security/two_factor/enroll');
  const secret = (await page.locator('.user-setting-content img').getAttribute('alt'))!;
  await submitPasscode(page, totpCode(secret, 0));
  await expect(page.getByText('successfully enrolled')).toBeVisible();

  await signInWithPassword(page, username);
  await page.waitForURL('**/user/two_factor');
  await submitPasscode(page, totpCode(secret, 1));
  await expect(page).not.toHaveURL(/\/user\/(login|two_factor)/);

  await signInWithPassword(page, username);
  await page.waitForURL('**/user/two_factor');
  for (let attempt = 0; attempt < 5; attempt++) {
    await submitPasscode(page, '0000000');
    await expect(page.getByLabel('Passcode')).toHaveValue('');
  }
  await expect(page.getByText('Your passcode is incorrect')).toBeVisible();
  await submitPasscode(page, '0000000');
  await expect(page.getByText('Too many incorrect passcodes')).toBeVisible();
});
