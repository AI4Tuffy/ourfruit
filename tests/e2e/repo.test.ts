import {env} from 'node:process';
import {test, expect} from '@playwright/test';
import {login, loginUser, apiCreateUser, apiCreateBranch, apiCreateFiles, apiCreateRepo, apiHeaders, randomString} from './utils.ts';

test('invite and accept a co-author across accounts', async ({page}) => {
  const name = `study-${randomString(8)}`;
  const guest = `author-${randomString(8)}`;
  const path = `/${env.OURFRUIT_TEST_E2E_USER}/${name}`;
  await apiCreateUser(page.request, guest);
  const response = await page.request.post('/api/v1/user/repos', {
    headers: apiHeaders(), data: {name, auto_init: true, multi_file: true},
  });
  expect(response.status()).toBe(201);
  await login(page);
  await page.goto(path);
  await page.getByRole('link', {name: 'Draft authors'}).click();
  await page.getByLabel('Invite a co-author').fill(`@${guest}`);
  await page.getByRole('button', {name: 'Send invitation'}).click();
  await expect(page.getByText('Awaiting reply')).toBeVisible();
  await page.context().clearCookies();
  await loginUser(page, guest);
  await page.goto('/-/author-invitations');
  await page.getByRole('button', {name: 'Accept', exact: true}).click();
  await expect(page.getByText('No pending invitations')).toBeVisible();
  await page.goto(`${path}?draft=true`);
  await expect(page.locator('.paper-byline')).toContainText(guest);
});

test('create a paper with a working draft', async ({page}) => {
  const repoName = `e2e-repo-${randomString(8)}`;
  await login(page);
  await page.setViewportSize({width: 360, height: 780});
  await page.goto('/repo/create');
  await expect.poll(() => page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(360);
  await expect(page.locator('input[name="auto_init"], input[name="default_branch"], input[name="object_format_name"]')).toHaveCount(0);
  await page.getByRole('textbox', {name: 'Paper title'}).fill('A new study');
  await expect(page.locator('[name=paper_authors]')).toHaveCount(0);
  await page.locator('[name=paper_keywords]').fill('data, samples');
  await page.locator('[name=paper_language]').fill('en');
  await page.getByRole('textbox', {name: 'Abstract'}).fill('A small study.');
  const next = page.getByRole('button', {name: 'Next', exact: true});
  const body = page.getByRole('textbox', {name: 'Manuscript', exact: true});
  await next.click();
  await body.fill('Methods');
  await page.getByRole('combobox', {name: 'Paragraph style'}).selectOption('2');
  await body.press('End');
  await body.press('Enter');
  await page.keyboard.type('Two groups.');
  await page.getByRole('button', {name: 'Markdown', exact: true}).click();
  await expect(body).toHaveValue('## Methods\n\nTwo groups.');
  await page.getByRole('button', {name: 'Rich text'}).click();
  await expect.poll(() => page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(360);
  await next.click();
  await page.getByRole('button', {name: 'Add reference'}).click();
  await page.getByRole('textbox', {name: 'Paper link, DOI or arXiv ID'}).fill('https://doi.org/10.1000/first');
  await expect(page.getByRole('textbox', {name: 'Version number'})).toHaveCount(0);
  await next.click();
  await expect(page.locator('.paper-edit-preview')).toContainText('Two groups.');
  await expect(page.getByRole('textbox', {name: 'Paper URL name'})).toHaveValue('a-new-study');
  await page.getByRole('textbox', {name: 'Paper URL name'}).fill(repoName);
  await page.getByRole('button', {name: 'Save working draft'}).click();
  await page.waitForURL(new RegExp(`/${env.OURFRUIT_TEST_E2E_USER}/${repoName}$`));
  await expect(page.getByRole('heading', {name: 'Methods'})).toBeVisible();
  await expect(page.getByRole('button', {name: 'Publish first version'})).toBeVisible();
  const byline = env.OURFRUIT_TEST_E2E_USER;
  await expect(page.locator('.paper-byline')).toHaveText(byline);
  await page.getByRole('link', {name: 'Edit working draft'}).click();
  await expect(page.getByRole('button', {name: 'Save manuscript'})).toBeVisible();
  await expect(body).toContainText('Two groups.');
  await expect.poll(() => page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(360);
  await page.getByRole('button', {name: 'Preview', exact: true}).press('Enter');
  const preview = page.locator('.paper-edit-preview');
  await expect(preview).toBeVisible();
  await expect(preview).toContainText('A small study.');
  await expect(preview.locator('.paper-byline')).toHaveText(byline);
  await expect(preview).toContainText('samples');
  await expect(preview.getByRole('link', {name: 'DOI 10.1000/first'})).toBeVisible();
  await page.getByRole('button', {name: 'Preview Changes'}).click();
  await expect(page.getByText('There are no changes to show.')).toBeVisible();
  await page.getByRole('button', {name: 'Write', exact: true}).click();
  await expect(body).toContainText('Two groups.');
  await expect(page.getByRole('textbox', {name: 'Paper title'})).toHaveValue('A new study');
  await page.getByRole('button', {name: 'Add reference'}).click();
  await page.getByRole('textbox', {name: 'Paper link, DOI or arXiv ID'}).last().fill('10.1000/FIRST');
  await page.getByRole('button', {name: 'Preview', exact: true}).click();
  await expect(page.getByText('Reference 2 duplicates reference 1.')).toBeVisible();
  await page.getByRole('button', {name: 'Write', exact: true}).click();
  await page.getByRole('textbox', {name: 'Paper link, DOI or arXiv ID'}).last().fill('https://arxiv.org/pdf/2301.12345v2.pdf');
  await expect(page.getByRole('textbox', {name: 'Version number'})).toHaveCount(0);
  await page.getByRole('button', {name: 'Remove reference'}).first().click();
  const save = page.getByRole('button', {name: 'Save manuscript'});
  await expect(save).toBeEnabled();
  await page.getByRole('textbox', {name: 'Paper title'}).fill('Revised title');
  await page.getByRole('textbox', {name: 'Abstract'}).fill('Revised abstract.');
  await save.click();
  await expect(page.getByRole('heading', {name: 'Revised title'})).toBeVisible();
  await expect(page.locator('.paper-abstract')).toContainText('Revised abstract.');
  await expect(page.getByText('DOI 10.1000/first')).toHaveCount(0);
  await expect(page.getByRole('link', {name: 'arXiv:2301.12345v2'})).toHaveAttribute('href', 'https://arxiv.org/abs/2301.12345v2');
});

test('import a manuscript, correct references and publish the first version', async ({page}) => {
  await login(page);
  await page.goto('/repo/create');
  const next = page.getByRole('button', {name: 'Next', exact: true});
  const title = page.getByRole('textbox', {name: 'Paper title'});
  await next.click();
  await expect(title).toBeFocused();
  await title.fill('分段阅读完成率');
  await next.click();
  const file = page.locator('.paper-body-field input[type=file]');
  const body = page.getByRole('textbox', {name: 'Manuscript', exact: true});
  await file.setInputFiles({name: 'study.txt', mimeType: 'text/plain', buffer: Buffer.from('共 40 条记录。')});
  await expect(body).toContainText('共 40 条记录。');
  await file.setInputFiles({name: 'study.md', mimeType: 'text/markdown', buffer: Buffer.from('# Replacement')});
  await page.getByRole('dialog').getByRole('button', {name: 'Cancel'}).click();
  await expect(body).toContainText('共 40 条记录。');
  await next.click();
  const refs = page.getByRole('textbox', {name: 'Paper link, DOI or arXiv ID'});
  for (const reference of ['10.1000/first', 'doi:10.1000/FIRST']) {
    await page.getByRole('button', {name: 'Add reference'}).click();
    await refs.last().fill(reference);
  }
  await next.click();
  await expect(page.getByText('Reference 2 duplicates reference 1.')).toBeVisible();
  await page.getByRole('button', {name: 'Remove reference'}).last().click();
  await page.getByRole('button', {name: 'Back', exact: true}).click();
  await expect(body).toContainText('共 40 条记录。');
  await next.click();
  await next.click();
  await expect(page.getByRole('textbox', {name: 'Paper URL name'})).toHaveValue(/^paper-\w+$/);
  await expect(page.getByRole('link', {name: 'DOI 10.1000/first'})).toBeVisible();
  await page.getByRole('button', {name: 'Save working draft'}).click();
  await page.getByRole('button', {name: 'Publish first version'}).click();
  await page.getByRole('dialog').getByRole('button', {name: 'Publish first version'}).click();
  await expect(page).toHaveURL(/\?revision=\d+$/);
  await expect(page.locator('.paper-manuscript')).toContainText('共 40 条记录。');
  await expect(page.getByRole('link', {name: 'DOI 10.1000/first'})).toBeVisible();
});

test('write, preview and publish a LaTeX paper and keep its source by version', async ({page}) => {
  const source = String.raw`\documentclass{article}
\title{Sample rates}
\author{Ana \and Bo}
\begin{document}
\maketitle
\begin{abstract}A controlled comparison.\end{abstract}
\section{Results}
Score \(x^2\).
\[\frac{18}{20}=0.9\]
\end{document}
`;
  await login(page);
  await page.setViewportSize({width: 360, height: 780});
  await page.goto('/repo/create');
  const picker = page.waitForEvent('filechooser');
  await page.getByRole('button', {name: 'Import LaTeX'}).click();
  await (await picker).setFiles({name: 'paper.tex', mimeType: 'application/x-tex', buffer: Buffer.from(source)});
  await expect(page.getByRole('textbox', {name: 'Paper title'})).toHaveValue('Sample rates');
  await expect(page.locator('[name=paper_authors]')).toHaveCount(0);
  await expect(page.getByRole('textbox', {name: 'Abstract'})).toHaveValue('A controlled comparison.');
  const next = page.getByRole('button', {name: 'Next', exact: true});
  await next.click();
  const body = page.getByRole('textbox', {name: 'Manuscript', exact: true});
  await expect(body).toHaveValue(source);
  await expect.poll(() => page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(360);
  await page.getByRole('button', {name: 'Preview LaTeX'}).click();
  const preview = page.locator('.paper-latex-preview');
  await expect(preview.getByRole('heading', {name: 'Results'})).toBeVisible();
  await expect(preview.locator('.katex')).toHaveCount(2);
  await page.locator('.paper-body-editor').getByRole('button', {name: 'Edit', exact: true}).click();
  await next.click();
  await next.click();
  await expect(page.locator('.paper-edit-preview .katex-display')).toHaveCount(1);
  await page.getByRole('textbox', {name: 'Paper URL name'}).fill(`rates-${randomString(8)}`);
  await page.getByRole('button', {name: 'Save working draft'}).click();
  await page.getByRole('button', {name: 'Publish first version'}).click();
  await page.getByRole('dialog').getByRole('button', {name: 'Publish first version'}).click();
  await expect(page).toHaveURL(/\?revision=\d+$/);
  await expect(page.locator('.paper-manuscript .katex')).toHaveCount(2);
  await expect(page.locator('.paper-manuscript')).not.toContainText('\\documentclass');
  const download = page.getByRole('link', {name: 'Download LaTeX source'});
  const original = await download.getAttribute('href');
  await page.getByRole('link', {name: 'Edit working draft'}).click();
  await expect(body).toHaveValue(source);
  const revised = source.replace('x^2', 'y^3');
  await body.fill(revised);
  await page.getByRole('button', {name: 'Save manuscript'}).click();
  await expect(download).toBeVisible();
  const getSource = async (url: string) => (await page.request.get(url)).text();
  expect(await getSource((await download.getAttribute('href'))!)).toBe(revised);
  expect(await getSource(original!)).toBe(source);
});

test('keep the manuscript when its proposed address is taken', async ({page, request}) => {
  const name = `study-${randomString(8)}`;
  await Promise.all([apiCreateRepo(request, {name}), login(page)]);
  await page.goto('/repo/create');
  await page.getByRole('textbox', {name: 'Paper title'}).fill(name);
  const next = page.getByRole('button', {name: 'Next', exact: true});
  await next.click();
  const markdown = '---\ntitle: Imported title\n---\n\n## Results\n\n| Group | Count |\n| --- | --- |\n| A | 17 |\n';
  await page.locator('.paper-body-field input[type=file]').setInputFiles({name: 'test.md', mimeType: 'text/markdown', buffer: Buffer.from(markdown)});
  const cell = page.getByRole('cell', {name: '17'});
  await cell.click();
  await page.keyboard.press('End');
  await page.keyboard.press('Backspace');
  await page.keyboard.type('8');
  await next.click();
  await next.click();
  const save = page.getByRole('button', {name: 'Save working draft'});
  await expect(page.getByRole('heading', {name, exact: true})).toBeVisible();
  await expect(page.getByRole('cell', {name: '18'})).toBeVisible();
  await save.click();
  await expect(page.getByText('This paper URL name is already in use.')).toBeVisible();
  await expect(page.getByRole('cell', {name: '18'})).toBeVisible();
  await page.getByRole('textbox', {name: 'Paper URL name'}).fill(`${name}-new`);
  await save.click();
  await expect(page.locator('.paper-reading-column').getByRole('cell', {name: '18'})).toBeVisible();
});

test('allow saving an empty working draft without publishing', async ({page}) => {
  await login(page);
  await page.goto('/repo/create');
  await page.getByRole('textbox', {name: 'Paper title'}).fill(`Empty draft ${randomString(8)}`);
  const next = page.getByRole('button', {name: 'Next', exact: true});
  await next.click();
  await next.click();
  await next.click();
  await page.getByRole('button', {name: 'Save working draft'}).click();
  await expect(page.getByText('This draft has no manuscript text yet.')).toBeVisible();
  await expect(page.getByText('Finished reading this paper?')).toHaveCount(0);
  await expect(page.getByRole('button', {name: 'Publish first version'})).toHaveCount(0);
});

test('delete a branch via its modal', async ({page, request}) => {
  const repoName = `e2e-branch-${randomString(8)}`;
  const owner = env.OURFRUIT_TEST_E2E_USER;
  await Promise.all([
    (async () => {
      await apiCreateRepo(request, {name: repoName});
      await apiCreateBranch(request, owner, repoName, 'feature');
    })(),
    login(page),
  ]);
  await page.goto(`/${owner}/${repoName}/branches`);
  await page.getByRole('button', {name: 'Delete Branch "feature"'}).click();
  const modal = page.getByRole('dialog');
  await expect(modal).toContainText('feature');
  await modal.getByRole('button', {name: 'Yes'}).click();
  await expect(page.locator('.flash-message')).toContainText('Branch "feature" has been deleted.');
});

test('file tree, go to file and tag selector navigate nested files', async ({page, request}) => {
  const repoName = `e2e-file-nav-${randomString(8)}`;
  const owner = env.OURFRUIT_TEST_E2E_USER;
  const tagName = 'review/café';
  const guideUrlPath = 'docs/%231%20guide.txt';
  await Promise.all([
    (async () => {
      await apiCreateRepo(request, {name: repoName, autoInit: false});
      await apiCreateFiles(request, owner, repoName, [
        {path: 'start.txt', content: 'Starting file content\n'},
        {path: 'docs/#1 guide.txt', content: 'Nested guide content\n'},
      ]);
      expect((await request.post(`/api/v1/repos/${owner}/${repoName}/tags`, {
        headers: apiHeaders(), data: {tag_name: tagName},
      })).status()).toBe(201);
    })(),
    login(page),
  ]);
  await page.goto(`/${owner}/${repoName}/src/branch/main/start.txt`);
  const tree = page.locator('#view-file-tree');
  await tree.getByRole('link', {name: 'docs', exact: true}).locator('.item-toggle svg').click();
  await tree.getByRole('link', {name: '#1 guide.txt', exact: true}).click();
  const guideContent = page.getByText('Nested guide content', {exact: true});
  await expect(guideContent).toBeVisible();
  await page.goBack();
  await expect(page.getByText('Starting file content', {exact: true})).toBeVisible();

  const search = page.getByRole('combobox', {name: 'Go to file'});
  await search.fill('docs/gu');
  await expect(page.getByRole('option')).toHaveText(['docs/#1 guide.txt']);
  await search.press('Enter');
  await page.waitForURL(`/${owner}/${repoName}/src/branch/main/${guideUrlPath}`);
  await expect(guideContent).toBeVisible();

  await page.getByText('main', {exact: true}).click();
  await expect(page.getByText('default', {exact: true})).toBeVisible();
  await page.getByRole('button', {name: 'Tags', exact: true}).click();
  await page.keyboard.insertText(tagName);
  const tagText = page.getByText(tagName, {exact: true});
  await expect(tagText).toBeVisible();
  await page.keyboard.press('ArrowDown');
  await page.keyboard.press('Enter');
  await page.waitForURL(`/${owner}/${repoName}/src/tag/review/caf%C3%A9/${guideUrlPath}`);
  await expect(guideContent).toBeVisible();
  await expect(tagText).toBeVisible();
});
