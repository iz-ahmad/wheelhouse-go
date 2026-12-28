import type { Page } from '@playwright/test'
import { expect, expectAccessible, shot, signIn, test } from './fixtures'

// Every test has a server of its own, because attempts are counted by network.

const heading = (page: Page, name: string) => page.getByRole('heading', { level: 1, name, exact: true })
const email = (page: Page) => page.getByLabel('Email')
const password = (page: Page) => page.getByLabel('Password')
const button = (page: Page, name: string) => page.getByRole('button', { name, exact: true })
const userButton = (page: Page) => page.getByRole('button', { name: /Ada Admin|AA/ })
const productName = (page: Page) => page.getByRole('textbox', { name: /^Name/ })

async function enter(page: Page, login: string, secret = 'password') {
  await email(page).fill(login)
  await password(page).fill(secret)
  await button(page, 'Sign in').click()
}

async function signOutFromMenu(page: Page) {
  await userButton(page).click()
  await page.getByRole('menuitem', { name: 'Sign out' }).click()
}

test('a link leads through the sign-in page and back, by keyboard', async ({ page, ownServer }) => {
  await page.goto(`${ownServer}/admin/products?search=chair`)

  await expect(heading(page, 'Sign in')).toBeVisible()
  await expect(email(page)).toBeFocused()
  await expectAccessible(page)
  await shot(page, 'sign_in', 'page')

  await page.keyboard.type('admin@example.com')
  await page.keyboard.press('Tab')
  await page.keyboard.type('password')
  await page.keyboard.press('Enter')

  await expect(page).toHaveURL(`${ownServer}/admin/products?search=chair`)
  await expect(heading(page, 'Products')).toBeVisible()
})

test('a wrong password keeps the email', async ({ page, ownServer }) => {
  await page.goto(`${ownServer}/admin`)

  await enter(page, 'admin@example.com', 'not-the-one')

  await expect(page.getByRole('alert')).toHaveText('These credentials do not match our records.')
  await expect(email(page)).toHaveValue('admin@example.com')
  await expect(password(page)).toHaveValue('')
  await expect(password(page)).toBeFocused()
  await expect(password(page)).toHaveAttribute('aria-invalid', 'true')
  await expectAccessible(page)
  await shot(page, 'sign_in', 'wrong_password')
})

test('a member is refused, and guessing is slowed down', async ({ page, ownServer }) => {
  await page.goto(`${ownServer}/admin`)

  await enter(page, 'member@example.com')

  await expect(page.getByRole('alert')).toHaveText("You don't have access to this panel.")
  await expectAccessible(page)
  await shot(page, 'sign_in', 'no_access')

  for (let attempt = 0; attempt < 6; attempt++) {
    await password(page).fill('not-the-one')
    await email(page).fill('admin@example.com')
    const answered = page.waitForEvent('load')
    await button(page, 'Sign in').click()
    await answered
  }

  await expect(page.getByRole('alert')).toContainText('Too many login attempts.')
  await expectAccessible(page)
  await shot(page, 'sign_in', 'rate_limited')
})

test.describe(() => {
  test.use({ javaScriptEnabled: false })

  test('signing in works without JavaScript', async ({ page, ownServer }) => {
    await page.goto(`${ownServer}/admin`)

    await enter(page, 'admin@example.com')

    await expect(page).toHaveURL(`${ownServer}/admin`)
    // Playwright finds no text inside noscript.
    expect(await page.content()).toContain('Turn on JavaScript to use this panel.')
  })
})

test('a refused user can sign out and sign in as someone else', async ({ page, ownServer, problems }) => {
  problems.allowConsole(/status of 403/)
  await signIn(page, 'member', ownServer)
  await page.goto(`${ownServer}/admin`)

  await expect(page.getByText('Signed in as Mel Member (member@example.com).')).toBeVisible()
  await expectAccessible(page)
  await shot(page, 'sign_in', 'refused')
  await button(page, 'Sign out').click()

  await expect(heading(page, 'Sign in')).toBeVisible()
  await enter(page, 'admin@example.com')
  await expect(page.getByRole('navigation').first()).toBeAttached()
  await expect(userButton(page)).toBeVisible()
})

test('signing out from the menu leaves nothing behind Back', async ({ page, ownServer }) => {
  await signIn(page, 'admin', ownServer)
  await page.goto(`${ownServer}/admin/products/1/edit`)
  await expect(productName(page)).toBeVisible()
  await userButton(page).click()
  await expect(page.getByRole('menuitem', { name: 'Sign out' })).toBeVisible()
  await expectAccessible(page)
  await shot(page, 'sign_in', 'user_menu')

  await page.getByRole('menuitem', { name: 'Sign out' }).click()

  await expect(heading(page, 'Sign in')).toBeVisible()
  await page.goBack()
  await expect(heading(page, 'Sign in')).toBeVisible()
  await expect(productName(page)).toHaveCount(0)
})

test('signing out stays on this site when the login page is on another', async ({ page }) => {
  // This server has a login route of its own, which leads to another one.
  const server = process.env.E2E_AWAY_URL as string
  await signIn(page, 'admin', server)
  await page.goto(`${server}/admin/products`)
  await expect(heading(page, 'Products')).toBeVisible()

  await signOutFromMenu(page)

  await expect(heading(page, "You've signed out.")).toBeVisible()
  await expectAccessible(page)
  await shot(page, 'sign_in', 'signed_out')
  await page.getByRole('link', { name: 'Sign in' }).click()
  await expect(page).toHaveURL(`${process.env.E2E_CLOSED_URL}/`)
})

test('signing out with unsaved changes asks first', async ({ page, ownServer }) => {
  await signIn(page, 'admin', ownServer)
  await page.goto(`${ownServer}/admin/products/1/edit`)
  await productName(page).fill('Half done')

  await signOutFromMenu(page)

  const asked = page.getByRole('alertdialog')
  await expect(asked).toBeVisible()
  await expectAccessible(page)
  await shot(page, 'sign_in', 'leave')
  await asked.getByRole('button', { name: 'Stay' }).click()
  await expect(productName(page)).toHaveValue('Half done')

  await signOutFromMenu(page)
  await asked.getByRole('button', { name: 'Leave' }).click()

  await expect(heading(page, 'Sign in')).toBeVisible()
})

test('a lost list page offers to sign in, and returns to the same address', async ({ page, context, ownServer, problems }) => {
  problems.allowConsole(/status of 401/)
  await signIn(page, 'admin', ownServer)
  await page.goto(`${ownServer}/admin/products?search=chair`)
  await expect(heading(page, 'Products')).toBeVisible()
  // An answer still on its way would set the session's cookie again.
  await page.waitForLoadState('networkidle')
  await context.clearCookies()

  await page.evaluate(() => window.dispatchEvent(new Event('focus')))

  await expect(page.getByRole('alert')).toContainText('Your session has ended.')
  await expectAccessible(page)
  await shot(page, 'sign_in', 'lost_page')
  await button(page, 'Sign in').click()
  await enter(page, 'admin@example.com')
  await expect(page).toHaveURL(`${ownServer}/admin/products?search=chair`)
  await expect(heading(page, 'Products')).toBeVisible()
})

test('a covered form comes back after signing in from a new tab', async ({ page, context, ownServer, problems }) => {
  problems.allowConsole(/status of 401/)
  await signIn(page, 'admin', ownServer)
  await page.goto(`${ownServer}/admin/products/1/edit`)
  await productName(page).fill('Still here')
  await context.clearCookies()
  await button(page, 'Save').click()
  const covered = page.getByRole('dialog', { name: 'Your session ended' })
  const link = covered.getByRole('link', { name: 'Sign in' })
  await expect(link).toHaveAttribute('target', '_blank')
  await expectAccessible(page)
  await shot(page, 'sign_in', 'covered')

  const asked = page.waitForResponse('**/api/v1/meta')
  await page.evaluate(() => window.dispatchEvent(new Event('focus')))
  await asked
  await expect(covered.getByRole('status')).toHaveText('')

  const opening = context.waitForEvent('page')
  await link.click()
  const tab = await opening
  await enter(tab, 'admin@example.com')
  await tab.waitForURL(`${ownServer}/admin`)
  await tab.close()
  await page.evaluate(() => window.dispatchEvent(new Event('focus')))

  await expect(covered).toHaveCount(0)
  await expect(productName(page)).toHaveValue('Still here')
  await button(page, 'Save').click()
  await expect(page.getByText('Changes saved.').first()).toBeVisible()
})

test('the panel’s own pages share one card', async ({ page, problems }) => {
  problems.allowConsole(/status of 403/)
  const onCard = async (title: string) => {
    await expect(heading(page, title)).toBeVisible()
    const card = page.getByRole('main').locator('[data-card]')
    await expect(card).toHaveCount(1)
    await expect(card.getByRole('heading', { level: 1 })).toBeVisible()
    const box = (await card.boundingBox())!
    const width = await page.evaluate(() => document.documentElement.clientWidth)
    expect(box.width).toBeLessThanOrEqual(400)
    expect(Math.abs(box.x - (width - box.x - box.width))).toBeLessThanOrEqual(2)
    expect(box.x).toBeGreaterThanOrEqual(16)
  }

  for (const width of [1280, 360]) {
    await page.setViewportSize({ width, height: 800 })
    await page.context().clearCookies()
    await page.goto(`${process.env.E2E_OPEN_URL}/admin/login`)
    await onCard('Sign in')

    await signIn(page, 'member', process.env.E2E_OPEN_URL)
    await page.goto(`${process.env.E2E_OPEN_URL}/admin`)
    await onCard("You don't have access to this panel.")

    await page.context().clearCookies()
    await signIn(page, 'admin', process.env.E2E_AWAY_URL)
    await page.goto(`${process.env.E2E_AWAY_URL}/admin/products`)
    await signOutFromMenu(page)
    await onCard("You've signed out.")
  }
})
