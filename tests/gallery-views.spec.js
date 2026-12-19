const { test, expect } = require('@playwright/test');
test.beforeEach(async ({ page }) => {
 await page.addInitScript(() => localStorage.setItem('bias.analytics-consent.v1', JSON.stringify({choice:'rejected',expiresAt:Date.now()+180*86400000})));
});

test('wish list welcome returns only when its data changes after opt-out', async ({ page }, testInfo) => {
 let title = 'Wishlist one';
 await page.route('**/api/sets?ribbon=wishlist*', route => route.fulfill({ json: { items: [{ id: 9001, title, group: 'aespa', date: '2026-12-19', source: 'shop', example: '', notes: '', images: [], style: { wishlist: true } }], total: 1 } }));
 await page.goto('/');
 if (testInfo.project.name === 'mobile') {
  await expect(page.locator('.wishlist-welcome')).toHaveCount(0);
  return;
 }
 await expect(page.getByRole('heading', { name: 'Before you dive in, do you have any of these?' })).toBeVisible();
 await page.locator('.wishlist-welcome-card').click();
 await expect(page.locator('dialog.wishlist-welcome')).toBeVisible();
 await page.getByRole('button', { name: 'Close dialog' }).click();
 await page.getByRole('checkbox', { name: /show it again/i }).check();
 await page.locator('.wishlist-welcome').click({ position: { x: 10, y: 10 } });
 await expect(page.locator('.wishlist-welcome')).toHaveCount(0);
 const unchanged = page.waitForResponse(response => response.url().includes('ribbon=wishlist'));
 await page.reload(); await unchanged;
 await expect(page.locator('.wishlist-welcome')).toHaveCount(0);
 title = 'Wishlist two';
 await page.reload();
 await expect(page.locator('.wishlist-welcome')).toBeVisible();
});

test('table shares filters and details, and switching views retains the loaded sets', async ({ page }) => {
 const setRequests = [];
 page.on('request', request => { if (request.url().includes('/api/sets?')) setRequests.push(request.url()); });
 await page.addInitScript(() => localStorage.setItem('bias.wishlist-welcome.hidden.v1', '1'));
 await page.goto('/');
 await page.locator('.quick-groups button').filter({hasText:'aespa'}).click();
 await expect(page.locator('.gallery-card')).toHaveCount(3);
 const titles = await page.locator('.card-title').allTextContents();
 const before = setRequests.length;
 await page.getByRole('button', { name: 'Switch to table view' }).click();
 await expect(page.locator('.gallery-table tbody tr')).toHaveCount(3);
 await expect(page).toHaveURL(/group=aespa.*view=table/);
 expect(setRequests.length).toBe(before);
 await expect(page.getByRole('columnheader', { name: 'Shop / source' })).toBeVisible();
 await page.getByRole('button', { name: `View ${titles[0]}`, exact: true }).click();
 await expect(page.getByRole('dialog')).toBeVisible();
 await page.getByRole('button', { name: 'Close dialog' }).click();
 await page.getByRole('button', { name: 'Switch to card view' }).click();
 await expect(page.locator('.card-title')).toHaveText(titles);
 expect(setRequests.length).toBe(before);
 await page.getByRole('button', { name: 'Switch to table view' }).click();
 await page.reload();
 await expect(page.locator('.gallery-table tbody tr')).toHaveCount(3);
});
