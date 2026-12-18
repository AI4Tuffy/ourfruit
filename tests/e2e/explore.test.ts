import {test, expect} from '@playwright/test';

test('explore repositories', async ({page}) => {
  await page.goto('/explore/repos');
  const search = page.getByRole('combobox', {name: 'Search papers, organizations and users'});
  await expect(search).toBeVisible();
  await expect(page.getByRole('heading', {name: 'Papers'})).toBeVisible();
  await expect(page.getByRole('combobox', {name: 'Filter', exact: true})).toBeVisible();
  await expect(page.getByLabel('Sort', {exact: true})).toBeVisible();
  const minimum = page.getByRole('combobox', {name: 'Minimum evidence'});
  await minimum.selectOption('L1');
  await page.getByRole('link', {name: 'With materials'}).click();
  await expect(page.getByText('Evidence L2', {exact: true})).toBeVisible();
  await expect(minimum).toHaveCount(0);
  await page.getByRole('link', {name: 'Latest publications'}).click();
  await expect(minimum).toHaveValue('L1');
  await search.fill('sample study');
  await search.press('Enter');
  await expect(search).toHaveValue('sample study');
  await expect(page).toHaveURL(/[?&]q=sample\+study/);
  await expect(minimum).toHaveValue('L1');

  await page.goto('/explore/repos?view=materials&q=nonexistent-study');
  await page.getByRole('link', {name: 'Clear search'}).click();
  await expect(page).toHaveURL(/\/explore\/repos\?view=materials$/);
  await expect(search).toHaveValue('');
});

test('Docs opens the current guide chapter and searches independently of the top bar', async ({page}) => {
  await page.goto('/explore/repos');
  await page.getByRole('button', {name: 'Navigation Menu'}).click();
  const popup = page.waitForEvent('popup');
  await page.getByRole('link', {name: 'Docs', exact: true}).click();
  const guide = await popup;
  const article = guide.getByRole('article');
  await expect(article.getByRole('heading', {name: 'Discovering papers'})).toBeInViewport();
  const search = guide.getByRole('searchbox', {name: 'Search docs'});
  await search.fill('verification nonexistent-term');
  await search.press('Enter');
  await expect(guide.getByText('No results found.')).toBeVisible();
  await search.fill('challenge table 2');
  await search.press('Enter');
  const results = guide.getByRole('main');
  await expect(results.getByRole('link', {name: /^FAQ/})).toBeVisible();
  await expect(results.getByRole('link', {name: /^Settings/})).toHaveCount(0);
  await expect(guide.getByRole('combobox', {name: 'Search papers'})).toHaveValue('');
  await results.getByRole('link', {name: /^FAQ/}).click();
  await expect(article.getByRole('heading', {name: /From challenge to correction/})).toBeVisible();
  await guide.getByRole('link', {name: 'Reports and endorsements', exact: true}).click();
  await expect(article.getByRole('heading', {name: 'Reports and endorsements'})).toBeInViewport();
});

test('explore users', async ({page}) => {
  await page.goto('/explore/repos?q=nobody');
  await page.getByRole('navigation', {name: 'Search type'}).getByRole('link', {name: 'Users'}).click();
  await expect(page).toHaveURL(/\/explore\/users\?q=nobody$/);
  await expect(page.getByPlaceholder('Search users…')).toBeVisible();
  await expect(page.getByLabel('Sort', {exact: true})).toBeVisible();
});

test('explore organizations', async ({page}) => {
  await page.goto('/explore/organizations');
  await expect(page.getByRole('navigation', {name: 'Navigation Bar'}).getByText('Explore', {exact: true})).toBeVisible();
  await expect(page.getByPlaceholder('Search orgs…')).toBeVisible();
  await expect(page.getByLabel('Sort', {exact: true})).toBeVisible();
  const search = page.getByRole('combobox', {name: 'Search papers'});
  await search.fill('nothing-matches');
  await expect(page.getByRole('option', {name: 'nothing-matches'})).toBeVisible();
  await search.press('Escape');
  await expect(page.getByRole('listbox')).toBeHidden();
  await expect(search).toHaveValue('nothing-matches');
  await search.press('Enter');
  await expect(page).toHaveURL(/\/explore\/repos\?q=nothing-matches$/);
});
