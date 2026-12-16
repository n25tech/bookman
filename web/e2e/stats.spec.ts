import { test, expect } from '@playwright/test';

const USER = process.env.BOOKMAN_E2E_USER ?? 'admin';
const PASSWORD = process.env.BOOKMAN_E2E_PASSWORD ?? 'password123';
const TITLE = process.env.BOOKMAN_E2E_BOOK ?? 'Bookman Test Book';

test('continue reading remove/finish actions, reader finish toggle, and reading stats', async ({ page }) => {
  expect((await page.request.post('/api/auth/login', { data: { username: USER, password: PASSWORD } })).ok()).toBeTruthy();
  let id = 0;
  for (const l of await (await page.request.get('/api/libraries')).json()) {
    const r = await (await page.request.get(`/api/libraries/${l.id}/books?q=${encodeURIComponent(TITLE)}`)).json();
    if (r.books.length) id = r.books[0].id;
  }
  await page.request.delete(`/api/books/${id}/progress`);

  // Save a reading position so the book shows up in Continue reading.
  const now = Date.now();
  expect((await page.request.put(`/api/books/${id}/progress`, {
    data: { page: 5, offset: 0, client_ts: now - 5 * 60_000, device: 'e2e' },
  })).ok()).toBeTruthy();
  expect((await page.request.put(`/api/books/${id}/progress`, {
    data: { page: 8, offset: 0, client_ts: now, device: 'e2e' },
  })).ok()).toBeTruthy();

  await page.goto('/');
  const contSection = page.locator('section', { has: page.getByRole('heading', { name: 'Continue reading' }) });
  await expect(contSection.locator('.cont-card')).toHaveCount(1);

  // Remove from continue reading, then undo.
  await contSection.getByRole('button', { name: `Remove ${TITLE} from continue reading` }).click({ force: true });
  await expect(contSection).toHaveCount(0);
  await page.getByRole('button', { name: 'Undo' }).click();
  await expect(contSection.locator('.cont-card')).toHaveCount(1);

  // Mark as finished from the Continue reading shelf.
  await contSection.getByRole('button', { name: `Mark ${TITLE} as finished` }).click({ force: true });
  await expect(contSection).toHaveCount(0);

  // Stats page shows the completed book in the 3-month view with reading time.
  await page.getByRole('link', { name: 'Stats' }).click();
  await expect(page.getByRole('heading', { name: 'Reading stats' })).toBeVisible();
  await expect(page.getByRole('heading', { name: /Completed · Last 3 months \(1\)/ })).toBeVisible();
  const row = page.locator('tbody tr', { hasText: TITLE });
  await expect(row).toBeVisible();
  await expect(row).toContainText('5 min');

  // Reader top bar reflects finished state and lets you toggle it back.
  await page.goto(`/read/${id}`);
  await expect(page.getByRole('button', { name: '✓ Finished' })).toBeVisible({ timeout: 20_000 });
  await page.getByRole('button', { name: '✓ Finished' }).click();
  await expect(page.getByRole('button', { name: '✓ Finish' })).toBeVisible();

  await page.request.delete(`/api/books/${id}/progress`);
});
