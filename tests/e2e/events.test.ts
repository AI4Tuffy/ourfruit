import {test, expect} from '@playwright/test';
import {loginUser, baseUrl, apiUserHeaders, apiCreateUser, apiCreateRepo, apiCreateIssue, randomString} from './utils.ts';

// The /-/ws WebSocket pipeline is push-only: every event is fired by the server
// immediately on the DB write. These tests exercise that each event type
// (notification-count, logout) reaches a connected tab.
test.describe('events', () => {
  test('notification count increases on new notification', async ({page, request}) => {
    const owner = `ev-notif-owner-${randomString(8)}`;
    const commenter = `ev-notif-commenter-${randomString(8)}`;
    const repoName = `ev-notif-${randomString(8)}`;

    await Promise.all([apiCreateUser(request, owner), apiCreateUser(request, commenter)]);

    await Promise.all([
      apiCreateRepo(request, {name: repoName, autoInit: false, headers: apiUserHeaders(owner)}),
      loginUser(page, owner),
    ]);
    await page.goto('/');
    await page.getByRole('button', {name: 'Navigation Menu'}).click();
    const menu = page.getByRole('navigation', {name: 'Navigation Menu'});
    await expect(menu.getByRole('link', {name: 'Home'})).toHaveAttribute('aria-current', 'page');
    await expect(menu.getByRole('link', {name: 'Dashboard'})).toHaveCount(0);
    const myPapers = menu.getByRole('link', {name: 'My papers'});
    await expect(myPapers).toHaveAttribute('href', `/${owner}?tab=repositories`);
    await expect(menu.getByRole('link', {name: 'View all'})).toHaveAttribute('href', `/${owner}?tab=repositories`);
    await expect(menu.getByRole('link', {name: 'New paper'})).toHaveAttribute('href', '/repo/create');
    await expect(menu.getByRole('link', {name: repoName})).toBeVisible();
    await expect(menu.getByRole('link', {name: 'Sign In'})).toHaveCount(0);
    const badge = menu.locator('.notification_count');
    await expect(badge).toBeHidden();

    await expect(page.locator('html[data-user-events-connected]')).toBeAttached();

    await apiCreateIssue(request, {owner, repo: repoName, title: 'events-notif', headers: apiUserHeaders(commenter)});
    await expect(badge).toHaveText('1');
    await expect(badge).toBeVisible();
    await myPapers.click();
    await expect(page.locator('#navbar .navbar-context')).toHaveText('My papers');
    await page.getByRole('button', {name: 'Navigation Menu'}).click();
    await expect(myPapers).toHaveAttribute('aria-current', 'page');
  });

  test('logout propagation', async ({browser, request}) => {
    const name = `ev-logout-${randomString(8)}`;

    await apiCreateUser(request, name);

    // Use a single context so both pages share the same session and SharedWorker
    const context = await browser.newContext({baseURL: baseUrl()});
    const page1 = await context.newPage();
    const page2 = await context.newPage();

    await loginUser(page1, name);

    // Navigate page2 so it connects to the shared event stream
    await page2.goto('/');

    // Verify page2 is logged in
    await expect(page2.getByRole('link', {name: 'Sign In'})).toBeHidden();
    // Wait until page2's event stream is connected, otherwise the logout event
    // can race the connection and be silently dropped.
    await expect(page2.locator('html[data-user-events-connected]')).toBeAttached();

    // Logout from page1 — this sends a logout event to all tabs
    await page1.goto('/user/logout');

    // page2 should be redirected via the logout event
    await expect(page2.getByRole('link', {name: 'Sign In'})).toBeVisible();

    await context.close();
  });
});
