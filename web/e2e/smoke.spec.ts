import { expect, test } from '@playwright/test';

const ADMIN_USERNAME = process.env.E2E_USERNAME || 'admin';
const ADMIN_PASSWORD = process.env.E2E_PASSWORD || 'admin123456';

test.describe('Wende CMDB core flows', () => {
  test('sign in and walk through topology, models, hosts, and statistics without errors', async ({
    page,
  }) => {
    const consoleErrors: string[] = [];
    const pageErrors: string[] = [];
    const badResponses: string[] = [];

    page.on('console', (msg) => {
      if (msg.type() === 'error') {
        consoleErrors.push(msg.text());
      }
    });
    page.on('pageerror', (err) => {
      pageErrors.push(err.message);
    });
    page.on('response', (res) => {
      const url = res.url();
      const status = res.status();
      if (status >= 500) {
        badResponses.push(`${status} ${url}`);
      }
      if (/\/api\/v2\b|\/api\/v1\/models(?:\/|$|\?)/.test(url)) {
        badResponses.push(`RETIRED_ENDPOINT ${status} ${url}`);
      }
    });

    // 1. Unauthenticated access redirects to /login
    await page.goto('/model/overview');
    await expect(page).toHaveURL(/\/login/);

    // 2. Sign in with valid credentials
    await page.locator('input[type="text"], input:not([type])').first().fill(ADMIN_USERNAME);
    await page.locator('input[type="password"]').first().fill(ADMIN_PASSWORD);
    await page.locator('button[type="submit"]').click();
    await expect(page).not.toHaveURL(/\/login/);

    // 3. Unified dynamic model overview & groups (B-set)
    await page.goto('/model/overview');
    await page.waitForLoadState('networkidle');
    await expect(page.locator('body')).toBeVisible();

    await page.goto('/model/groups');
    await page.waitForLoadState('networkidle');

    // 4. Business topology entry
    await page.goto('/business');
    await page.waitForLoadState('networkidle');

    // 5. Resource pool hosts & real audit-backed delete history
    await page.goto('/resource/host');
    await page.waitForLoadState('networkidle');

    await page.goto('/resource/host/deleteHistory');
    await page.waitForLoadState('networkidle');

    // 6. Analysis audit & statistics (zero mock data)
    await page.goto('/analysis/audit');
    await page.waitForLoadState('networkidle');

    await page.goto('/analysis/statistics');
    await page.waitForLoadState('networkidle');

    expect(pageErrors, `Uncaught page errors: ${pageErrors.join('; ')}`).toEqual([]);
    expect(
      badResponses,
      `Unexpected server or retired-route responses: ${badResponses.join('; ')}`,
    ).toEqual([]);
    expect(consoleErrors, `Browser console errors: ${consoleErrors.join('; ')}`).toEqual([]);
  });
});
