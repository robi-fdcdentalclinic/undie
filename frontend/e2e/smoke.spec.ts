import { expect, test } from '@playwright/test'

test.describe('Undie smoke flows @smoke', () => {
  test('shows onboarding options when no projects exist and persists admin sub-tab URL', async ({ page }) => {
    await page.route('**/api/authentication/oauth/providers', (route) =>
      route.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify({ providers: [] }) }),
    )
    await page.route('**/api/projects/search*', (route) =>
      route.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify({ projects: [] }) }),
    )

    await page.goto('/projects')
    await expect(page.getByRole('heading', { name: 'Connect your first repository' })).toBeVisible()
    await expect(page.getByRole('button', { name: 'Get Workflow YAML' })).toBeVisible()

    await page.getByRole('link', { name: 'Admin' }).click()
    await expect(page).toHaveURL(/\/admin/)
  })

  test('renders Quality Gates and warns when bootstrap admin uses default password', async ({ page }) => {
    await page.route('**/api/authentication/oauth/providers', (route) =>
      route.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify({ providers: [] }) }),
    )
    await page.route('**/api/authentication/login', (route) =>
      route.fulfill({
        status: 200,
        contentType: 'application/json',
        body: JSON.stringify({
          token: 'e2e_tok',
          defaultPasswordWarning: true,
          user: { id: 'u-1', login: 'admin', name: 'Administrator', email: 'admin@localhost', role: 'admin', active: true, createdAt: '2026-12-14T00:00:00Z' },
        }),
      }),
    )
    await page.route('**/api/notifications', (route) =>
      route.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify({ notifications: [], unreadCount: 0 }) }),
    )
    await page.route('**/api/qualitygates/list', (route) =>
      route.fulfill({
        status: 200,
        contentType: 'application/json',
        body: JSON.stringify({
          qualitygates: [{ id: 'g1', name: 'Undie way', isDefault: true, conditions: [], createdAt: '2026-12-14T00:00:00Z', updatedAt: '2026-12-14T00:00:00Z' }],
        }),
      }),
    )

    await page.goto('/quality-gates')
    await expect(page.getByText('Undie way')).toBeVisible()

    await page.getByRole('button', { name: 'Sign in' }).click()
    await page.locator('form input[type="password"]').fill('admin')
    await page.locator('form button[type="submit"]').click()

    await expect(page.getByText(/default password/i)).toBeVisible()
    await expect(page.getByRole('button', { name: 'Change Password' })).toBeVisible()
  })
})
