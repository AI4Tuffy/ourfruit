import {test, expect} from '@playwright/test';
import {assertClipboardText, assertNoJsError} from './utils.ts';

test('ourfruit CLI downloads and terminal commands', async ({page}) => {
  await page.goto('/-/docs/paper-cli');
  await page.getByRole('link', {name: 'Download ourfruit CLI'}).click();
  await expect(page.getByRole('heading', {name: 'ourfruit CLI', exact: true})).toBeVisible();
  const response = await page.request.get('/api/v1/cli');
  expect(response.ok()).toBe(true);
  const info = await response.json();
  expect(info.html_url).toBe(page.url());
  expect(info.latest_release_url).toBe(new URL('/api/v1/cli/releases/latest', page.url()).href);

  const url = page.url().split('/-/cli')[0];
  await expect(page.getByText(`ourfruit --url '${url}' auth login`, {exact: true})).toBeVisible();
  await expect(page.getByText('Approve access in the browser window that opens.', {exact: true})).toBeVisible();
  await expect(page.getByText('ourfruit uninstall', {exact: true})).toBeVisible();
  await page.getByText('PowerShell', {exact: true}).click();
  await page.getByRole('button', {name: 'Copy install command'}).click();
  await assertClipboardText(page, `Invoke-RestMethod '${url}/-/cli/install.ps1' | Invoke-Expression`);
  await page.getByText('macOS / Linux', {exact: true}).click();
  await page.getByRole('button', {name: 'Copy install command'}).click();
  await assertClipboardText(page, `curl -fsSL '${url}/-/cli/install.sh' | sh && export PATH="$HOME/.local/bin:$PATH"`);
  const download = page.waitForEvent('download');
  await page.getByRole('link', {name: 'Download for Linux (x64)'}).click();
  expect((await download).suggestedFilename()).toMatch(/^ourfruit-cli-.+-linux-amd64\.zip$/);
  await assertNoJsError(page);
});

test('browser parses the site manifest', async ({page, browserName}) => {
  test.skip(browserName !== 'chromium', 'only CDP exposes the parsed manifest'); // eslint-disable-line playwright/no-skipped-test -- conditional skip, the reason is in the message
  await page.goto('/');
  const cdp = await page.context().newCDPSession(page);
  const {errors, manifest} = await cdp.send('Page.getAppManifest');
  expect(errors).toEqual([]);
  expect(manifest.icons).not.toHaveLength(0);
});
