import {env} from 'node:process';
import {test, expect, type APIRequestContext} from '@playwright/test';
import {
  apiCreateBranchProtection, apiCreateFiles, apiCreatePR, apiCreateRepo, apiHeaders, assertNoJsError, login, randomString,
} from './utils.ts';

const owner = env.OURFRUIT_TEST_E2E_USER;

async function apiCreateMergeablePR(request: APIRequestContext, prepareRepo?: (repo: string) => Promise<unknown>, base = 'main') {
  const repo = `e2e-merge-box-${randomString(8)}`;
  await apiCreateRepo(request, {name: repo});
  await Promise.all([
    apiCreateFiles(request, owner, repo, [{path: 'feat.txt', content: 'feature\n'}], {branch: 'main', newBranch: 'feat'}),
    prepareRepo?.(repo),
  ]);
  return `/${owner}/${repo}/pulls/${await apiCreatePR(request, owner, repo, 'feat', base, 'merge box test')}`;
}

test('one acceptance action respects the configured strategy and requires an explicit protection override', async ({page, request}) => {
  const [prLink] = await Promise.all([
    apiCreateMergeablePR(request, async (repo) => {
      await apiCreateBranchProtection(request, owner, repo, 'main', {required_approvals: 1});
      await expect(await request.patch(`/api/v1/repos/${owner}/${repo}`, {
        headers: apiHeaders(), data: {default_merge_style: 'squash'},
      })).toBeOK();
    }),
    login(page),
  ]);
  await page.goto(prLink);
  const box = page.locator('#revision-status');
  const apply = box.getByRole('button', {name: 'Apply to working draft', exact: true});
  await expect(apply).toBeVisible();
  await expect(box.locator('form').getByRole('button')).toHaveCount(1);
  await expect(box.getByRole('button', {name: /command line|choose how to accept/i})).toHaveCount(0);
  await expect(box).not.toContainText(/squash|command line|rebase|fast-forward/i);
  await apply.press('Enter');
  await expect(page.getByRole('dialog')).toHaveCount(0);
  await box.getByRole('checkbox', {name: 'Accept despite unmet review requirements'}).check();
  await apply.press('Enter');
  const confirmation = page.getByRole('dialog');
  await expect(confirmation).toContainText('Some review requirements are still unmet.');
  const [acceptance] = await Promise.all([
    page.waitForRequest((req) => req.method() === 'POST' && new URL(req.url()).pathname === `${prLink}/merge`),
    confirmation.getByRole('button', {name: 'Confirm acceptance'}).click(),
  ]);
  expect(acceptance.postData()).toContain('squash');
  await expect(page.getByText('Accepted', {exact: true})).toBeVisible();
  await assertNoJsError(page);
});

test('an outdated revision can be updated without a strategy menu', async ({page, request}) => {
  const [prLink] = await Promise.all([
    apiCreateMergeablePR(request, (repo) => apiCreateFiles(request, owner, repo, [{path: 'base.txt', content: 'base\n'}], {branch: 'main', newBranch: 'base'}), 'base'),
    login(page),
  ]);
  await page.goto(prLink);
  await expect(page.getByText('The original draft has changed')).toBeVisible();
  await expect(page.getByRole('button', {name: 'Revision update options'})).toHaveCount(0);
  const [updateRequest] = await Promise.all([
    page.waitForRequest((req) => req.method() === 'POST' && new URL(req.url()).pathname === `${prLink}/update`),
    page.getByRole('button', {name: 'Update proposed revision'}).click(),
  ]);
  expect(new URL(updateRequest.url()).searchParams.has('style')).toBe(false);
  await expect(page.locator('.flash-success')).toContainText('Proposed revision updated');
  await page.getByRole('link', {name: /Edit history 2/}).click();
  await expect(page.getByRole('link', {name: 'Proposed revision updated'})).toBeVisible();
  await assertNoJsError(page);
});

test('branch deleted by a merge can be restored from the timeline', async ({page, request}) => {
  const [prLink] = await Promise.all([
    apiCreateMergeablePR(request),
    login(page),
  ]);
  expect((await request.post(`/api/v1/repos${prLink}/merge`, {headers: apiHeaders(), data: {Do: 'merge', delete_branch_after_merge: true}})).ok()).toBe(true);
  await page.goto(prLink);
  await page.getByRole('button', {name: 'Restore proposed draft'}).click();
  await expect(page.getByText('Proposed draft restored')).toBeVisible();
  await assertNoJsError(page);
});
