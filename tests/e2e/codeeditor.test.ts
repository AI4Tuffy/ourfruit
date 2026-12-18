import {env} from 'node:process';
import {expect, test} from '@playwright/test';
import {login, apiCreateFiles, apiCreateRepo, randomString} from './utils.ts';

test('codeeditor textarea updates correctly', async ({page, request}) => {
  const repoName = `e2e-codeeditor-${randomString(8)}`;
  const owner = env.OURFRUIT_TEST_E2E_USER;
  await Promise.all([
    (async () => {
      await apiCreateRepo(request, {name: repoName});
      await apiCreateFiles(request, owner, repoName, [{path: '.editorconfig', content: '[*]\nindent_size = 2\n'}], {newBranch: 'feature'});
    })(),
    login(page),
  ]);
  await page.goto(`/${owner}/${repoName}/_new/feature`);
  await page.locator('.cm-content[role="textbox"]').click();
  await page.keyboard.press('Tab');
  await expect(page.locator('textarea[name="content"]')).toHaveValue('  ');
});

test('preview and propose a markdown edit', async ({page, request}) => {
  const repoName = `e2e-editor-preview-${randomString(8)}`;
  const owner = env.OURFRUIT_TEST_E2E_USER;
  const repoPath = `/${owner}/${repoName}`;
  const filePath = 'docs/guide.md';
  const unchangedLine = 'Original guide context.';
  const proposedHeading = 'Proposed guide heading';
  await Promise.all([
    (async () => {
      await apiCreateRepo(request, {name: repoName, autoInit: false});
      await apiCreateFiles(request, owner, repoName, [{path: filePath, content: `${unchangedLine}\n`}]);
    })(),
    login(page),
  ]);

  await page.goto(`${repoPath}/src/branch/main/${filePath}`);
  await page.getByRole('link', {name: 'Edit File', exact: true}).click();
  await page.waitForURL(`${repoPath}/_edit/main/${filePath}`);

  const main = page.getByRole('main');
  const commitButton = main.getByRole('button', {name: 'Save changes', exact: true});
  await expect(commitButton).toBeDisabled();
  await main.getByRole('textbox').filter({hasText: unchangedLine}).fill(
    `${unchangedLine}\n\n### ${proposedHeading}\n\n[Notes](notes.md)\n`,
  );
  await expect(commitButton).toBeEnabled();

  await main.getByText('Preview', {exact: true}).click();
  await expect(main.getByRole('heading', {name: proposedHeading, exact: true})).toBeVisible();
  await expect(main.getByRole('link', {name: 'Notes', exact: true})).toHaveJSProperty(
    'href', new URL(`${repoPath}/src/branch/main/docs/notes.md`, page.url()).href,
  );

  await main.getByText('Preview Changes', {exact: true}).click();
  const changes = main.locator('.paper-change-list');
  const heading = changes.getByRole('heading', {name: proposedHeading, exact: true});
  await expect(heading).toBeVisible();
  await expect(changes.getByRole('link', {name: 'Notes'})).toHaveAttribute('href', /docs\/notes\.md$/);
  await expect(changes).not.toContainText(unchangedLine);
  await expect(changes).not.toContainText('###');

  await main.getByRole('radio', {
    name: 'Save a separate copy and submit it for review on the next page.', exact: true,
  }).check();
  await expect(main.locator('input[name="new_branch_name"]')).toHaveCount(0);
  await main.getByRole('button', {name: 'Save and continue to review', exact: true}).click();
  await page.waitForURL(`${repoPath}/compare/main...*`);
  await expect(main.locator('.choose.branch')).toHaveCount(0);
  await expect(heading).toBeVisible();
  await expect(changes).not.toContainText(unchangedLine);
  await expect(changes).not.toContainText('###');

  await main.getByRole('button', {name: 'Propose a revision', exact: true}).click();
  await expect(main.getByPlaceholder('Title', {exact: true})).toBeVisible();
});
