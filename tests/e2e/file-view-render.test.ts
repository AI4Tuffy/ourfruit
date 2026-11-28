import {env} from 'node:process';
import {expect, test} from '@playwright/test';
import {apiCreateRepo, apiCreateFiles, assertFlushWithParent, assertNoJsError, randomString} from './utils.ts';

test('pdf file', async ({page, request}) => {
  const repoName = `e2e-pdf-render-${randomString(8)}`;
  const owner = env.OURFRUIT_TEST_E2E_USER;
  await apiCreateRepo(request, {name: repoName});
  await apiCreateFiles(request, owner, repoName, [{path: 'test.pdf', content: '%PDF-1.0\n%%EOF\n'}]);
  await page.goto(`/${owner}/${repoName}/src/branch/main/test.pdf`);
  const container = page.locator('.file-view-render-container');
  test.skip(!await page.evaluate(() => navigator.pdfViewerEnabled), 'the browser has no built-in PDF viewer, e.g. the headless shell'); // eslint-disable-line playwright/no-skipped-test -- conditional skip, the reason is in the message
  await expect(container).toHaveAttribute('data-render-name', 'pdf-viewer');
  await expect.poll(async () => (await container.boundingBox())!.height).toBeGreaterThan(300);
  await assertFlushWithParent(container, page.locator('.file-view'));
});

test('code line anchors', async ({page, request}) => {
  const repoName = `e2e-line-anchor-${randomString(8)}`;
  const owner = env.OURFRUIT_TEST_E2E_USER;
  await apiCreateRepo(request, {name: repoName});
  await apiCreateFiles(request, owner, repoName, [{path: 'test.txt', content: 'a\n'}]);
  const url = `/${owner}/${repoName}/src/branch/main/test.txt`;
  await page.goto(`${url}#L0`);
  await page.goto(`${url}#L1`);
  await expect(page.locator('.code-view tr.active')).toHaveCount(1);
  await assertNoJsError(page);
});
