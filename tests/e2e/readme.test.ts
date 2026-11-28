import {env} from 'node:process';
import {test, expect} from '@playwright/test';
import {apiCreateFiles, apiCreateRepo, randomString} from './utils.ts';

test('repo readme', async ({page}) => {
  const repoName = `e2e-readme-${randomString(8)}`;
  const owner = env.OURFRUIT_TEST_E2E_USER;
  await apiCreateRepo(page.request, {name: repoName});
  await apiCreateFiles(page.request, owner, repoName, [{path: 'README.md', content: `# ${repoName}\n`}]);
  await page.goto(`/${owner}/${repoName}/src/branch/main`);
  await expect(page.locator('#readme')).toContainText(repoName);
});
