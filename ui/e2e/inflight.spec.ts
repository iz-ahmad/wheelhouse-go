import type { Page, Route } from '@playwright/test'
import { expect, signIn, test } from './fixtures'

// What changes under a form: a request still running, another user, an unanswered draft.

const heading = (page: Page, name: string) => page.getByRole('heading', { level: 1, name })
const name = (page: Page) => page.getByRole('textbox', { name: /^Name/ })
const button = (page: Page, label: string) => page.getByRole('button', { name: label, exact: true })
const notice = (page: Page, text: string) => page.getByRole('status').filter({ hasText: text })
const crumb = (page: Page, label: string) => page.getByRole('navigation', { name: 'Breadcrumb' }).getByRole('link', { name: label })
const offer = (page: Page) => page.getByRole('region', { name: /^Unsaved changes from/ })
const stored = (page: Page) =>
  page.evaluate(() => Object.keys(localStorage).filter((key) => key.startsWith('wheelhouse:draft:')).map((key) => localStorage.getItem(key)).join())

async function open(page: Page, server: string, path = '/products/1/edit') {
  await signIn(page, 'admin', server)
  await page.goto(`${server}/admin${path}`)
  await expect(name(page)).toBeVisible()
}

const reload = async (page: Page) => {
  page.once('dialog', (dialog) => void dialog.accept())
  await page.reload()
  await expect(name(page)).toBeVisible()
}

// Holds the next write back until it is let go.
async function hold(page: Page, url: string, method: string) {
  let go = () => {}
  const gate = new Promise<void>((resolve) => (go = resolve))
  let held = () => {}
  const arrived = new Promise<void>((resolve) => (held = resolve))
  await page.route(url, async (route: Route) => {
    if (route.request().method() !== method || route.request().headers()['precognition']) {
      return route.continue()
    }
    held()
    await gate

    return route.continue()
  })

  return { arrived, go }
}

// Another save lands first, so that this page's is refused as stale.
async function changeElsewhere(page: Page, server: string, to: string) {
  const url = `${server}/admin/api/v1/resources/products/records/1`
  const current = (await (await page.request.get(url)).json()) as { version: string; values: Record<string, { value: string | null }> }
  const values = Object.fromEntries(Object.entries(current.values).map(([key, input]) => [key, input.value]))
  const response = await page.request.put(url, {
    data: { ...values, name: to, _version: current.version },
    headers: { 'Sec-Fetch-Site': 'same-origin' },
  })
  expect(response.status()).toBe(200)
}

test('the form takes no changes while it is saving', async ({ page, ownServer }) => {
  await open(page, ownServer)
  const save = await hold(page, '**/resources/products/records/1', 'PUT')
  await name(page).fill('Sent')
  await button(page, 'Save').click()
  await save.arrived

  await expect(page.getByText('Saving…')).toBeVisible()
  await name(page).press('End')
  await name(page).pressSequentially(' and more')
  await expect(name(page)).toHaveValue('Sent')
  save.go()

  await expect(notice(page, 'Changes saved.')).toBeVisible()
  await expect(name(page)).toHaveValue('Sent')
  await expect(page.getByText('Saving…')).toHaveCount(0)
})

test('Enter in the conflict dialog changes nothing', async ({ page, ownServer, problems }) => {
  problems.allowConsole(/status of 409/)
  await open(page, ownServer)
  await name(page).fill('Mine')
  await changeElsewhere(page, ownServer, 'Theirs')
  await name(page).press('Enter')
  const asked = page.getByRole('alertdialog')
  await expect(asked.getByRole('button', { name: 'Cancel' })).toBeFocused()

  await page.keyboard.press('Enter')

  await expect(asked).toHaveCount(0)
  await expect(name(page)).toHaveValue('Mine')
})

test('a conflict that can’t be shown says so', async ({ page, ownServer, problems }) => {
  problems.allowConsole(/status of 409|Failed to load resource/)
  await page.route('**/assets/Conflict-*.js', (route) => route.abort())
  await open(page, ownServer)
  await name(page).fill('Mine')
  await changeElsewhere(page, ownServer, 'Theirs')

  await button(page, 'Save').click()

  await expect(page.getByRole('alert')).toContainText('Reload the page and try again.')
  await expect(name(page)).toHaveValue('Mine')
})

for (const signal of ['focus', 'visibilitychange']) {
  test(`another user signing in replaces the page on ${signal}`, async ({ page, ownServer, context }) => {
    await open(page, ownServer)
    await name(page).fill('Admin’s words')
    await context.clearCookies()
    await signIn(page, 'support', ownServer)

    await page.evaluate((type) => (type === 'focus' ? window : document).dispatchEvent(new Event(type)), signal)

    await expect(page.getByRole('button', { name: /Sam Support/ })).toBeVisible()
    await expect(name(page)).toHaveValue('Cast iron skillet')
    await expect(offer(page)).toHaveCount(0)
  })
}

test('a user who may not open the panel replaces the page too', async ({ page, ownServer, context, problems }) => {
  problems.allowConsole(/status of 403/)
  await open(page, ownServer)
  await name(page).fill('Admin’s words')
  await context.clearCookies()
  await signIn(page, 'member', ownServer)

  await page.evaluate(() => window.dispatchEvent(new Event('focus')))

  await expect(name(page)).toHaveCount(0)
})

test('saving leaves an unanswered draft to be answered', async ({ page, ownServer }) => {
  await open(page, ownServer)
  await name(page).fill('Half done')
  await expect(page.getByText('Draft saved')).toBeVisible()
  await reload(page)
  await expect(offer(page)).toBeVisible()

  await page.getByRole('textbox', { name: /^Weight/ }).fill('2.5')
  await button(page, 'Save').click()

  await expect(notice(page, 'Changes saved.')).toBeVisible()
  expect(await stored(page)).toContain('Half done')
  await offer(page).getByRole('button', { name: 'Restore' }).click()
  await expect(name(page)).toHaveValue('Half done')
  await expect(page.getByRole('textbox', { name: /^Weight/ })).toHaveValue('2.5')
})

test('saving what the draft holds answers it, and typing is kept again', async ({ page, ownServer }) => {
  await open(page, ownServer)
  await name(page).fill('Half done')
  await expect(page.getByText('Draft saved')).toBeVisible()
  await reload(page)

  await name(page).fill('Half done')
  await button(page, 'Save').click()

  await expect(notice(page, 'Changes saved.')).toBeVisible()
  await expect(offer(page)).toHaveCount(0)
  expect(await stored(page)).toBe('')
  await name(page).fill('And on')
  await expect(page.getByText('Draft saved')).toBeVisible()
})

test('restoring keeps an amount with the currency chosen since', async ({ page, ownServer }) => {
  await open(page, ownServer)
  await page.getByRole('textbox', { name: 'Price' }).fill('99.00')
  await expect(page.getByText('Draft saved')).toBeVisible()
  await reload(page)
  const currency = page.getByRole('combobox', { name: /currency/i })
  await currency.selectOption('USD')

  await offer(page).getByRole('button', { name: 'Restore' }).click()

  await expect(currency).toHaveValue('USD')
  await expect(page.getByRole('textbox', { name: 'Price' })).toHaveValue('4.50')
})

test('a create that finishes after the page was left moves nobody', async ({ page, ownServer }) => {
  await open(page, ownServer, '/suppliers/new')
  await name(page).fill('Oakworks')
  await page.getByRole('textbox', { name: /email/i }).fill('hello@example.com')
  await page.getByRole('textbox', { name: /^Country/ }).fill('SE')
  const create = await hold(page, '**/resources/suppliers/records', 'POST')
  await button(page, 'Create').click()
  await create.arrived
  await crumb(page, 'Suppliers').click()
  await page.getByRole('alertdialog').getByRole('button', { name: 'Leave' }).click()
  await page.getByRole('link', { name: 'New supplier' }).first().click()
  await name(page).fill('Still typing')

  create.go()

  await expect(notice(page, 'Supplier created.')).toBeVisible()
  await expect(heading(page, 'New supplier')).toBeVisible()
  await expect(name(page)).toHaveValue('Still typing')
})

test('a delete that finishes after the page was left moves nobody', async ({ page, ownServer }) => {
  await open(page, ownServer)
  const remove = await hold(page, '**/resources/products/records/1', 'DELETE')
  await button(page, 'Delete').click()
  await page.getByRole('alertdialog').getByRole('button', { name: 'Move to trash' }).click()
  await remove.arrived
  await page.getByRole('alertdialog').getByRole('button', { name: 'Cancel' }).click()
  await crumb(page, 'Products').click()
  await page.getByRole('link', { name: 'New product' }).click()
  await name(page).fill('Still typing')

  remove.go()

  await expect(notice(page, 'is in the trash.')).toBeVisible()
  await expect(name(page)).toHaveValue('Still typing')
  await expect(heading(page, 'New product')).toBeVisible()
})
