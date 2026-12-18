import {env} from 'node:process';
import {test, expect} from '@playwright/test';
import {login, apiCreateRepo, apiCreateFiles, apiCreatePR, apiHeaders, randomString} from './utils.ts';

test('save a draft revision, edit its title and mark it ready for review', async ({page, request}) => {
  const repoName = `e2e-pr-create-${randomString(8)}`;
  const owner = env.OURFRUIT_TEST_E2E_USER;
  await apiCreateRepo(request, {name: repoName});
  await Promise.all([
    apiCreateFiles(request, owner, repoName, [{path: 'feat.txt', content: 'feature content\n'}], {branch: 'main', newBranch: 'feat'}),
    login(page),
  ]);
  // expand=1 opens the review form directly.
  await page.goto(`/${owner}/${repoName}/compare/main...feat?expand=1`);

  const title = `e2e-pr-${randomString(8)}`;
  await page.getByPlaceholder('Title').fill(title);
  await page.getByRole('button', {name: 'Save as draft', exact: true}).click();

  await page.waitForURL(new RegExp(`/${owner}/${repoName}/pulls/\\d+$`), {waitUntil: 'domcontentloaded'});
  await expect(page.getByRole('heading', {name: title})).toBeVisible();
  await expect(page.locator('.issue-state-label')).toHaveText('Draft');
  await expect(page.locator('#issue-title-display')).not.toContainText('WIP:');

  const titleEditor = page.locator('#issue-title-editor');
  await page.locator('#issue-title-display').getByRole('button', {name: 'Edit'}).click();
  await expect(titleEditor.getByRole('textbox')).toHaveValue(title);
  await titleEditor.getByRole('textbox').fill('edited title');
  await titleEditor.getByRole('button', {name: 'Save'}).click();
  await expect(page.getByRole('heading', {name: 'edited title'})).toBeVisible();
  await expect(page.locator('.issue-state-label')).toHaveText('Draft');
  await expect(page.getByRole('main')).not.toContainText('WIP:');
  await page.getByRole('button', {name: 'Mark as ready for review'}).click();
  await expect(page.locator('.issue-state-label')).toHaveText('Pending');
  await expect(page.getByRole('heading', {name: 'edited title'})).toBeVisible();
});

test('revision history and title editing hide branch names even after a target change', async ({page, request}) => {
  const repoName = `e2e-pr-target-${randomString(8)}`;
  const owner = env.OURFRUIT_TEST_E2E_USER;
  const createPR = (async () => {
    await apiCreateRepo(request, {name: repoName});
    await Promise.all([
      apiCreateFiles(request, owner, repoName, [{path: 'feat.txt', content: 'feature content\n'}], {branch: 'main', newBranch: 'feat'}),
      apiCreateFiles(request, owner, repoName, [{path: 'release.txt', content: 'release content\n'}], {branch: 'main', newBranch: 'release'}),
    ]);
    return apiCreatePR(request, owner, repoName, 'feat', 'main', 'title');
  })();
  const [index] = await Promise.all([createPR, login(page)]);
  const update = await request.patch(`/api/v1/repos/${owner}/${repoName}/pulls/${index}`, {
    headers: apiHeaders(), data: {base: 'release'},
  });
  await expect(update).toBeOK();
  expect((await update.json()).base.ref).toBe('release');
  await page.goto(`/${owner}/${repoName}/pulls/${index}`, {waitUntil: 'domcontentloaded'});

  await expect(page.locator('.issue-title-meta')).not.toContainText(/\b(main|feat|release)\b/);
  await expect(page.getByText('changed the draft under review', {exact: false})).toBeVisible();
  await page.locator('#issue-title-display').getByRole('button', {name: 'Edit'}).click();
  await expect(page.locator('#issue-title-editor').getByRole('textbox')).toHaveValue('title');
  await expect(page.locator('#pull-target-branch')).toHaveCount(0);
  await page.locator('#issue-title-editor').getByRole('button', {name: 'Cancel'}).click();
  await page.getByRole('link', {name: /Edit history/}).click();
  const history = page.locator('.paper-list-box');
  await expect(history).not.toContainText(/\b[a-f0-9]{7,40}\b|SHA1/);
  const edit = history.locator('a.list-item-large-title');
  const editPath = (await edit.getAttribute('href'))!;
  await edit.click();
  await expect(page.getByRole('link', {name: 'feat.txt'})).toBeVisible();
  await expect(page.locator('.paper-passage[data-side=right]')).toContainText('feature content');
  await expect(page.getByRole('main')).not.toContainText(editPath.split('/').at(-1)!.slice(0, 7));
});
