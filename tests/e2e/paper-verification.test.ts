import {env} from 'node:process';
import {test, expect, type APIRequestContext} from '@playwright/test';
import {apiCreateFiles, apiCreateRepo, apiCreateUser, apiHeaders, apiUserHeaders, login, randomString, testUserPassword} from './utils.ts';

async function publishStudy(request: APIRequestContext, root: string): Promise<number> {
  const headers = apiHeaders();
  const draft = await request.get(`/api/v1/repos${root}/paper?draft=true`, {headers});
  await expect(draft).toBeOK();
  const {commit} = await draft.json();
  const publish = await request.post(`/api/v1/repos${root}/paper/revisions`, {headers, data: {commit, title: 'Baseline'}});
  await expect(publish).toBeOK();
  return (await publish.json()).id;
}

test('a reader can save a result without opening it and find it in the unread list', async ({page, request}) => {
  const name = `study-${randomString(8)}`;
  const root = `/${env.OURFRUIT_TEST_E2E_USER}/${name}`;
  await Promise.all([apiCreateRepo(request, {name}), login(page)]);
  await publishStudy(request, root);
  await page.goto(`/explore/repos?q=${name}`);
  const main = page.getByRole('main');
  await main.getByRole('button', {name: 'Save to reading list'}).click();
  await main.getByRole('link', {name: 'Reading list'}).click();
  await main.getByRole('link', {name: 'Unread'}).click();
  await main.getByRole('searchbox').fill(name);
  await main.getByRole('searchbox').press('Enter');
  await expect(page).toHaveURL(/view=unread.*q=study-/);
  await main.getByRole('link', {name, exact: true}).click();
  await expect(page).toHaveURL(root);
  await page.goBack();
  await page.reload();
  await expect(main.getByRole('link', {name, exact: true})).toHaveCount(0);
  await main.getByRole('link', {name: 'All', exact: true}).click();
  await expect(main.getByRole('link', {name, exact: true})).toBeVisible();
});

test('a reader suggests an edit and an author proposes a separate manuscript for review', async ({page, browser, request}) => {
  const owner = env.OURFRUIT_TEST_E2E_USER;
  const name = `proposal-${randomString(8)}`;
  const root = `/${owner}/${name}`;
  const reader = `reader-${randomString(8)}`;
  const author = await browser.newPage({reducedMotion: 'reduce'});
  await Promise.all([apiCreateRepo(request, {name, autoInit: false}), apiCreateUser(request, reader), login(author)]);
  const manuscript = '---\ntitle: Sample counts\n---\n\nOriginal observation.';
  await Promise.all([
    apiCreateFiles(request, owner, name, [{path: 'paper.md', content: manuscript}]),
    login(page, reader, testUserPassword),
  ]);
  const revision = await publishStudy(request, root);
  await page.goto(`${root}?revision=${revision}`);
  await page.getByRole('link', {name: 'Propose a revision', exact: true}).click();
  await expect(page.getByRole('link', {name: 'Edit working draft'})).toHaveCount(0);
  await page.getByRole('link', {name: 'Suggested edit', exact: true}).click();
  const dialog = page.getByRole('dialog');
  await expect(dialog.getByRole('combobox')).toHaveValue('suggested_edit');
  await expect(dialog.getByLabel('Exact original passage')).toBeVisible();
  await expect(dialog.getByRole('link', {name: /Original passage/})).toBeVisible();

  await author.goto(`${root}/pulls`);
  await author.getByRole('link', {name: 'Edit working draft'}).click();
  await expect(author.getByRole('textbox', {name: 'Paper title'})).toHaveValue('Sample counts');
  const body = author.getByRole('textbox', {name: 'Manuscript', exact: true});
  await expect(body).toContainText('Original observation.');
  await expect(body).not.toContainText('title:');
  await body.fill('Original observation.\n\nProposed observation.');
  await author.getByRole('button', {name: 'Save and continue to review'}).click();
  await expect(author.locator('.paper-passage[data-side=right] .paper-passage-prose')).toHaveText('Original observation. Proposed observation.');
  await expect(author.locator('.lines-num, .blob-hunk, .diff-detail-stats')).toHaveCount(0);
  await author.getByPlaceholder('Title', {exact: true}).fill('Clarify sample size');
  await author.getByRole('button', {name: 'Submit for review', exact: true}).click();
  await expect(author.getByRole('heading', {name: /Clarify sample size/})).toBeVisible();
  const status = author.locator('#revision-status');
  await expect(status.getByRole('link', {name: 'Compare side by side'})).toBeVisible();
  await expect(status.getByRole('button', {name: /Command line|Choose how|Select merge style/})).toHaveCount(0);
  await status.getByRole('button', {name: 'Apply to working draft'}).click();
  const confirmation = author.getByRole('dialog');
  await expect(confirmation.getByRole('button', {name: 'Confirm acceptance'})).toBeVisible();
  await expect(confirmation).toContainText('Published versions stay unchanged.');
  await expect(confirmation.getByRole('textbox')).toHaveCount(0);
  await confirmation.getByRole('button', {name: 'Cancel'}).click();
  await expect(confirmation).toBeHidden();
  await expect(status.getByRole('link', {name: 'Compare side by side'})).toBeVisible();
  await author.getByRole('link', {name: 'Changes', exact: true}).click();
  const passage = author.locator('.paper-passage[data-side=right]');
  await expect(passage).toBeVisible();
  await author.setViewportSize({width: 390, height: 844});
  await expect(passage).toContainText('Proposed observation.');
  await expect(author.getByRole('link', {name: 'Changes', exact: true})).toBeInViewport({ratio: 1});
  await passage.getByRole('button', {name: 'Comment on this passage'}).click();
  await expect(passage.getByRole('textbox')).toBeVisible();
  await passage.getByRole('button', {name: 'Cancel', exact: true}).click();
  await expect(passage.getByRole('textbox')).toHaveCount(0);
  await author.goto(`${root}?draft=true`);
  await expect(author.locator('.paper-manuscript')).not.toContainText('Proposed observation.');
  await author.close();

  await page.goto(`${root}/pulls`);
  await page.getByRole('link', {name: 'Compare side by side'}).click();
  await expect(page.locator('.paper-pull-pane')).toHaveCount(2);
  await expect(page.locator('.paper-pull-pane').last().locator('[data-paper-change]')).toHaveText('Proposed observation.');
  await page.getByRole('button', {name: 'Jump to change'}).click();
  await expect(page.locator('.is-current-change')).toBeInViewport();
  await page.getByRole('button', {name: 'Review', exact: true}).click();
  await expect(page.getByRole('button', {name: 'Request changes'})).toBeEnabled();
});

test('a published version shows the reports and their affiliations', async ({page, request}) => {
  const name = `study-${randomString(8)}`;
  const root = `/${env.OURFRUIT_TEST_E2E_USER}/${name}`;
  const reader = `reader-${randomString(8)}`;
  await Promise.all([apiCreateRepo(request, {name}), apiCreateUser(request, reader), login(page)]);
  const revision = await publishStudy(request, root);
  const response = await request.post(`/api/v1/repos${root}/paper/attestations`, {
    headers: apiUserHeaders(reader),
    data: {revision, verdict: 'falsified', summary: 'Table 2 omits a baseline.', evidence_url: 'https://example.org/baseline'},
  });
  await expect(response).toBeOK();
  await page.goto(root);
  await page.getByRole('link', {name: 'Submit a report'}).click();
  const dialog = page.getByRole('dialog');
  await expect(dialog).toBeVisible();
  await expect(dialog.locator('input[name="revision"]')).toHaveValue(String(revision));
  await expect(dialog.getByLabel('Evidence URL', {exact: true})).toHaveJSProperty('required', true);
  await dialog.getByRole('textbox', {name: 'Evidence URL', exact: true}).fill('https://example.org/measurements');
  await dialog.getByLabel('Summary').fill('Measured the published specimen.');
  await dialog.getByRole('button', {name: 'Confirm'}).click();
  const report = page.getByRole('article').filter({hasText: 'Measured the published specimen.'});
  await expect(report.getByText('Version publisher')).toBeVisible();
  await expect(page.getByRole('link', {name: '1 reproduction report'})).toBeVisible();
  await expect(page.getByRole('link', {name: '1 counterevidence report'})).toBeVisible();
  await expect(page.getByText('Affiliation unconfirmed')).toBeVisible();
  await expect(report.getByRole('link', {name: 'Evidence URL'})).toHaveAttribute('href', 'https://example.org/measurements');
  await page.getByRole('link', {name: '1 counterevidence report'}).click();
  await expect(page.getByRole('article')).toHaveCount(1);
  await expect(page.getByText(/0 affiliated · 1 affiliation unconfirmed/)).toBeVisible();
  await page.getByRole('link', {name: 'All reports'}).click();
  await expect(page.getByRole('article')).toHaveCount(2);
});

test('a reader can follow a table challenge through a correction without moving the original report', async ({page, browser, request}) => {
  const owner = env.OURFRUIT_TEST_E2E_USER;
  const name = `study-${randomString(8)}`;
  const root = `/${owner}/${name}`;
  const reader = `reader-${randomString(8)}`;
  const author = await browser.newPage({reducedMotion: 'reduce'});
  await page.emulateMedia({reducedMotion: 'reduce'});
  await Promise.all([apiCreateRepo(request, {name, autoInit: false}), apiCreateUser(request, reader), login(author)]);
  await Promise.all([
    apiCreateFiles(request, owner, name, [{path: 'paper.md', content: '---\ntitle: Sample counts\n---\n\n| Count |\n| --- |\n| 1200 |\n'}]),
    login(page, reader, testUserPassword),
  ]);
  const revision = await publishStudy(request, root);
  await page.goto(root);
  await page.getByRole('link', {name: 'Discuss this table'}).click();
  const dialog = page.getByRole('dialog');
  await dialog.getByRole('combobox').selectOption('challenge');
  await dialog.getByLabel('Discussion topic').fill('Are duplicates included?');
  await dialog.getByRole('button', {name: 'Start a discussion'}).click();
  const thread = `${root}/discussions/1`;
  await page.waitForURL(thread);
  await expect(page.getByRole('link', {name: /Original passage · /})).toBeVisible();
  await page.getByRole('link', {name: /Submit a report · /}).click();
  await expect(dialog.getByRole('spinbutton')).toHaveValue('1');
  await expect(dialog.getByRole('combobox')).toHaveValue('challenged');
  await dialog.getByLabel('Summary').fill('52 duplicate rows');
  await dialog.getByRole('button', {name: 'Confirm'}).click();
  await page.getByRole('article').getByRole('link', {name: 'Discussion #1'}).click();
  await page.locator('summary').filter({hasText: 'Suggested edit'}).click();
  await page.getByLabel('Exact original passage').fill('1200');
  await page.getByLabel('Replacement text').fill('1148');
  await page.getByRole('button', {name: 'Suggested edit'}).click();
  await expect(page.locator('ins')).toHaveText('1148');

  await author.goto('/dashboard');
  await author.locator('.dashboard-todo').getByRole('link', {name: 'Are duplicates included?'}).click();
  await author.waitForURL(thread);
  await author.getByRole('button', {name: 'Apply to working draft'}).click();
  await author.waitForURL((url) => url.pathname === root && url.searchParams.has('paper_commit'));
  await author.getByRole('link', {name: 'Revision history'}).click();
  await author.getByRole('button', {name: 'Publish a revision'}).click();
  await author.getByLabel('What changed in this revision?').fill('Remove duplicate rows');
  await author.getByRole('dialog').getByRole('button', {name: 'Publish a revision'}).click();
  await expect(author.getByRole('cell', {name: '1148'})).toBeVisible();
  await author.goto(thread);
  await author.getByText('Resolve in a newer version', {exact: true}).click();
  await author.getByRole('combobox', {name: 'Revision history'}).selectOption('2');
  await author.getByRole('button', {name: 'Confirm', exact: true}).click();
  await expect(author.getByRole('link', {name: /Resolution · /})).toBeVisible();
  await author.close();

  await page.reload();
  await expect(page.getByRole('link', {name: 'Reports and endorsements'})).toHaveAttribute('href', `${root}/verifications?revision=${revision}`);
  await page.getByRole('link', {name: /Reports · /}).click();
  await page.getByRole('button', {name: 'Submit a report'}).click();
  await expect(dialog.getByRole('spinbutton')).toHaveValue('');
  await dialog.getByLabel('Evidence URL', {exact: true}).fill('https://example.org/recount');
  await dialog.getByLabel('Summary').fill('1148 unique rows');
  await dialog.getByRole('button', {name: 'Confirm'}).click();
  await expect(page.getByRole('article')).toContainText('1148 unique rows');
  await page.goto(thread);
  await page.getByRole('link', {name: /Update my report · /}).click();
  await expect(dialog.getByLabel('Summary')).toHaveValue('52 duplicate rows');
  await expect(dialog.getByRole('spinbutton')).toHaveValue('1');
});

test('an account holder can correct authorship after a paper is archived', async ({page, request}) => {
  const name = `study-${randomString(8)}`;
  const root = `/${env.OURFRUIT_TEST_E2E_USER}/${name}`;
  const reader = `reader-${randomString(8)}`;
  await Promise.all([apiCreateRepo(request, {name}), apiCreateUser(request, reader)]);
  const revision = await publishStudy(request, root);
  await expect(await request.post(`/api/v1/repos${root}/paper/attestations`, {
    headers: apiUserHeaders(reader),
    data: {revision, verdict: 'reproduced', declared_coauthor: true, summary: 'The stated result was reproduced.', evidence_url: 'https://example.org/results'},
  })).toBeOK();
  await expect(await request.patch(`/api/v1/repos${root}`, {headers: apiHeaders(), data: {archived: true}})).toBeOK();
  await login(page, reader, testUserPassword);
  await page.goto(`${root}/verifications?revision=${revision}`);
  await page.getByText('Manuscript authorship', {exact: true}).click();
  await expect(page.getByRole('button', {name: 'Confirm authorship'})).toHaveCount(0);
  await page.getByRole('button', {name: 'Remove link'}).click();
  await expect(page.getByRole('article').getByText('Affiliation unconfirmed')).toBeVisible();
  await expect(page.getByText('Manuscript authorship', {exact: true})).toHaveCount(0);
});

test('inline citations retain the original passage after a revision', async ({page, request}) => {
  const owner = env.OURFRUIT_TEST_E2E_USER;
  const name = `source-${randomString(8)}`;
  const root = `/${owner}/${name}`;
  const paper = `followup-${randomString(8)}`;
  const header = `---\ntitle: ${name}\n---\n\n`;
  await Promise.all([apiCreateRepo(request, {name, autoInit: false}), login(page)]);
  await apiCreateFiles(request, owner, name, [{path: 'paper.md', content: `${header}Old result.\n\nStable.\n\nObsolete.`}]);
  const original = await publishStudy(request, root);
  await page.goto('/repo/create');
  await page.getByRole('textbox', {name: 'Paper title'}).fill(paper);
  const next = page.getByRole('button', {name: 'Next', exact: true});
  await next.click();
  const dialog = page.getByRole('dialog');
  async function selectParagraph(n: string) {
    await dialog.getByRole('button', {name: new RegExp(name)}).click();
    await dialog.getByRole('combobox').selectOption(n);
    await dialog.getByRole('button', {name: 'Insert citation'}).click();
  }
  const insert = page.getByRole('button', {name: 'Insert citation'});
  await insert.click();
  await dialog.getByRole('searchbox').fill(name);
  await selectParagraph('1');
  await page.keyboard.press('Enter');
  await page.keyboard.insertText('Follow-up ');
  await insert.click();
  await selectParagraph('3');
  await expect(page.getByRole('textbox', {name: 'Manuscript', exact: true}).locator('p')).toHaveText(['[1]', 'Follow-up [1]']);
  await next.click();
  await expect(page.getByRole('textbox', {name: 'Citation key'})).toHaveCount(1);
  await next.click();
  await expect(page.locator('.paper-cite')).toHaveCount(2);
  await page.getByRole('textbox', {name: 'Paper URL name'}).fill(paper);
  await page.getByRole('button', {name: 'Save working draft'}).click();
  await page.waitForURL(`/${owner}/${paper}`);
  await publishStudy(request, `/${owner}/${paper}`);
  const url = `/api/v1/repos${root}/contents/paper.md`;
  const headers = apiHeaders();
  const {sha} = await (await request.get(url, {headers})).json();
  await expect(await request.put(url, {headers, data: {sha, content: Buffer.from(`${header}New result.\n\nStable.`).toString('base64')}})).toBeOK();
  await publishStudy(request, root);
  await page.reload();
  const body = page.locator('.paper-manuscript');
  await expect(body.locator('p')).toHaveText(['[1]Passage changed', 'Follow-up [1]Passage removed']);
  await expect(body.getByRole('link', {name: 'Passage changed'})).toBeVisible();
  await expect(body.getByRole('link', {name: 'Passage removed'})).toBeVisible();
  await body.getByRole('link', {name: 'Passage removed'}).click();
  await expect(page.locator('.paper-pull-pane :target')).toHaveText('Obsolete.');
  await expect(page.locator('.paper-pull-pane').last()).toContainText('New result.');
  await page.getByRole('button', {name: 'Next change'}).click();
  await expect(page.locator('.is-current-change')).toHaveText(['Old', 'New']);
  await page.getByRole('button', {name: 'Previous change'}).click();
  await expect(page.locator('.is-current-change')).toHaveText('Obsolete.');
  await expect(page.locator('.is-current-change')).toBeInViewport();
  await page.goBack();
  await body.getByRole('link', {name: '[1]'}).first().click();
  await expect(page.locator('.paper-references li:target')).toHaveCount(1);
  await page.getByRole('link', {name: 'Original passage'}).last().click();
  await expect(page).toHaveURL(`${root}?revision=${original}#paper-passage-3`);
  await expect(page.locator('.paper-manuscript :target')).toHaveText('Obsolete.');
  await page.goto(`${root}/citations?tab=cited_by`);
  await expect(page.getByRole('link', {name: paper, exact: true})).toBeVisible();
  await page.getByRole('link', {name: 'Citations in text'}).click();
  await expect(page.locator('.paper-references li:target')).toHaveCount(1);
  await page.locator('.paper-cite-return').last().click();
  await expect(body.locator('.paper-cite:target + .citation-status')).toHaveText('Passage removed');
});
