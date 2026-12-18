import {env} from 'node:process';
import {test, expect} from '@playwright/test';
import {login, logout, randomString} from './utils.ts';

test.beforeEach(async ({page}) => {
  await page.goto('/user/sign_up');
});

test('register page has form', async ({page}) => {
  await expect(page.getByLabel('Username')).toBeVisible();
  await expect(page.getByLabel('Email Address')).toBeVisible();
  await expect(page.getByLabel('Password', {exact: true})).toBeVisible();
  await expect(page.getByLabel('Confirm Password')).toBeVisible();
  await expect(page.getByRole('button', {name: 'Register Account'})).toBeVisible();
});

test('register with empty fields shows error', async ({page}) => {
  // HTML5 required attribute prevents submission, so verify the fields are required
  await expect(page.locator('input[name="user_name"][required]')).toBeVisible();
  await expect(page.locator('input[name="email"][required]')).toBeVisible();
  await expect(page.locator('input[name="password"][required]')).toBeVisible();
  await expect(page.locator('input[name="retype"][required]')).toBeVisible();
});

test('register with mismatched passwords shows error', async ({page}) => {
  await page.getByLabel('Username').fill('e2e-register-mismatch');
  await page.getByLabel('Email Address').fill(`e2e-register-mismatch@${env.OURFRUIT_TEST_E2E_DOMAIN}`);
  await page.getByLabel('Password', {exact: true}).fill('password123!');
  await page.getByLabel('Confirm Password').fill('different123!');
  await page.getByRole('button', {name: 'Register Account'}).click();
  await expect(page.locator('.ui.negative.message')).toBeVisible();
});

test('register then login', async ({page}) => {
  const username = `e2e-register-${randomString(8)}`;
  const email = `${username}@${env.OURFRUIT_TEST_E2E_DOMAIN}`;
  const password = 'password123!';

  await page.getByLabel('Username').fill(username);
  await page.getByLabel('Email Address').fill(email);
  await page.getByLabel('Password', {exact: true}).fill(password);
  await page.getByLabel('Confirm Password').fill(password);
  await page.getByRole('button', {name: 'Register Account'}).click();

  // After successful registration, should be redirected away from sign_up
  await expect(page).not.toHaveURL(/sign_up/);

  // Logout then login with the newly created account
  await logout(page);
  await login(page, username, password);
});

test('register with existing username shows error', async ({page}) => {
  await page.getByLabel('Username').fill(env.OURFRUIT_TEST_E2E_USER);
  await page.getByLabel('Email Address').fill(`e2e-duplicate@${env.OURFRUIT_TEST_E2E_DOMAIN}`);
  await page.getByLabel('Password', {exact: true}).fill('password123!');
  await page.getByLabel('Confirm Password').fill('password123!');
  await page.getByRole('button', {name: 'Register Account'}).click();
  await expect(page.locator('.ui.negative.message')).toBeVisible();
});

test('switch between registration and sign in from the form heading on mobile', async ({page}) => {
  await page.setViewportSize({width: 360, height: 780});
  const context = page.locator('#navbar .navbar-context');
  await expect(context).toHaveText('Register');
  await expect(context).toBeVisible();
  const main = page.getByRole('main');
  const heading = main.locator('header');
  await expect(heading.getByRole('heading', {name: 'Register'})).toBeVisible();
  await expect.poll(() => page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(360);
  await heading.getByRole('link', {name: 'Sign in now!'}).click();
  await expect(page).toHaveURL(/\/user\/login$/);
  await expect(context).toHaveText('Sign In');
  await expect(context).toBeVisible();
  await heading.getByRole('link', {name: 'Register now.'}).click();
  await expect(page).toHaveURL(/\/user\/sign_up$/);
  await expect(main.getByLabel('Username')).toBeFocused();
});
