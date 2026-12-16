import { test, expect } from '@playwright/test';

const USER = process.env.BOOKMAN_E2E_USER ?? 'admin';
const PASSWORD = process.env.BOOKMAN_E2E_PASSWORD ?? 'password123';
const TITLE = process.env.BOOKMAN_E2E_BOOK ?? 'Bookman Test Book';

test('book notes stay on every page, link to pages, reload, export, and undo delete', async ({ page }) => {
  expect((await page.request.post('/api/auth/login', { data: { username: USER, password: PASSWORD } })).ok()).toBeTruthy();
  let id = 0;
  for (const l of await (await page.request.get('/api/libraries')).json()) {
    const r = await (await page.request.get(`/api/libraries/${l.id}/books?q=${encodeURIComponent(TITLE)}`)).json();
    if (r.books.length) id = r.books[0].id;
  }
  for (const n of await (await page.request.get(`/api/books/${id}/notes`)).json()) await page.request.delete(`/api/notes/${n.id}`);
  await page.request.delete(`/api/books/${id}/progress`);

  const pageBox = () => page.getByLabel('Page', { exact: true });
  await page.goto(`/read/${id}`);
  await expect(page.locator('.pdf .page[data-page-number="1"] canvas')).toBeVisible({ timeout: 20_000 });

  await page.getByRole('button', { name: '+ Book note' }).click();
  const card = page.locator('article.note').first();
  const textarea = card.locator('textarea');
  await expect(textarea).toBeFocused();
  await textarea.pressSequentially('**Start** here. ');

  // Read on to page 5 and link it from the same note.
  await pageBox().fill('5');
  await pageBox().press('Enter');
  await expect(pageBox()).toHaveValue('5');
  await card.getByRole('button', { name: '🔗 p. 5' }).click();
  await textarea.press('End');
  await textarea.pressSequentially(' Ending: [[p. 9]]');
  await expect(textarea).toHaveValue('**Start** here. [[p. 5]] Ending: [[p. 9]]');
  await expect(card.getByText('Saved')).toBeVisible({ timeout: 5000 });

  // In preview, Markdown renders and page links jump; the book note stays visible on the new page.
  await card.getByRole('button', { name: 'Preview' }).click();
  await expect(card.locator('.md strong')).toHaveText('Start');
  await card.getByRole('link', { name: 'p. 9' }).click();
  await expect(pageBox()).toHaveValue('9');
  await expect(page.locator('article.note')).toHaveCount(1);

  // After a reload the book note comes back rendered as Markdown.
  await page.reload();
  await expect(page.locator('article.note .md strong')).toHaveText('Start', { timeout: 20_000 });

  // Export renders the book note with plain page references.
  const md = await (await page.request.get(`/api/books/${id}/notes/export.md`)).text();
  expect(md).toContain('## Book notes\n\n**Start** here. p. 5 Ending: p. 9');

  // Delete with undo.
  await page.getByRole('button', { name: 'Delete note' }).click();
  await expect(page.locator('article.note')).toHaveCount(0);
  await page.getByRole('button', { name: 'Undo' }).click();
  await expect(page.locator('article.note')).toHaveCount(1);
});
