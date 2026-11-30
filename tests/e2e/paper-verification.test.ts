import {env} from 'node:process';
import {test, expect} from '@playwright/test';
import {apiCreateRepo, apiHeaders, login, randomString} from './utils.ts';

test('an author can record evidence against a published version', async ({page, request}) => {
  const name = `study-${randomString(8)}`;
  const root = `/${env.OURFRUIT_TEST_E2E_USER}/${name}`;
  await Promise.all([apiCreateRepo(request, {name}), login(page)]);
  const headers = apiHeaders();
  const draft = await request.get(`/api/v1/repos${root}/paper?draft=true`, {headers});
  await expect(draft).toBeOK();
  const {commit} = await draft.json();
  const publish = await request.post(`/api/v1/repos${root}/paper/revisions`, {headers, data: {commit, title: 'Baseline'}});
  await expect(publish).toBeOK();
  await page.goto(root);
  await page.getByRole('link', {name: 'Submit evidence'}).click();
  await page.getByRole('button', {name: 'Submit evidence'}).click();
  const dialog = page.getByRole('dialog');
  await dialog.getByRole('textbox', {name: 'Evidence URL', exact: true}).fill('https://example.org/measurements');
  await dialog.getByLabel('Summary').fill('Measured the published specimen.');
  await dialog.getByRole('button', {name: 'Confirm'}).click();
  const report = page.locator('details').filter({hasText: 'Measured the published specimen.'});
  await report.getByText('Author or collaborator self-report').click();
  await expect(report.getByText('Measured the published specimen.')).toBeVisible();
  await expect(report.getByRole('link', {name: 'Evidence URL'})).toHaveAttribute('href', 'https://example.org/measurements');
});
