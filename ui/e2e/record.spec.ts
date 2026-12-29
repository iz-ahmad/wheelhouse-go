import type { Page, Request } from '@playwright/test'
import { expect, expectAccessible, shot, signIn, test } from './fixtures'

const heading = (page: Page, name: string) => page.getByRole('heading', { level: 1, name })
const name = (page: Page) => page.getByRole('textbox', { name: /^Name/ })
const button = (page: Page, label: string) => page.getByRole('button', { name: label, exact: true })
const dialog = (page: Page) => page.getByRole('alertdialog')
const notice = (page: Page, text: string | RegExp) => page.getByRole('status').filter({ hasText: text })
const crumb = (page: Page, label: string) => page.getByRole('navigation', { name: 'Breadcrumb' }).getByRole('link', { name: label })
const ended = (page: Page) => page.getByRole('dialog', { name: 'Your session ended' })

interface Detail {
  values: Record<string, { value: string | null }>
}

async function record(page: Page, server: string, key: number): Promise<Detail['values']> {
  const response = await page.request.get(`${server}/admin/api/v1/resources/products/records/${key}`)
  expect(response.status()).toBe(200)

  return ((await response.json()) as Detail).values
}

// A product opens on the page it is read on, which leads to its form.
async function edit(page: Page, title: string) {
  await page.getByRole('link', { name: title }).click()
  await page.getByRole('main').getByRole('link', { name: 'Edit', exact: true }).click()
}

// A save, not the live check of one field.
const saving = (request: Request) => request.method() === 'PUT' && !request.headers()['precognition']

async function open(page: Page, server: string, path = '/products/1/edit') {
  await signIn(page, 'admin', server)
  await page.goto(`${server}/admin${path}`)
  await expect(page.getByRole('heading', { level: 1 })).toBeVisible()
}

test('deleting asks first, and says what happened', async ({ page, ownServer }) => {
  await open(page, ownServer, '/products/2/edit')

  await button(page, 'Delete').click()

  await expect(dialog(page)).toContainText('Move “Percale sheet set” to the trash?')
  await expect(dialog(page).getByRole('button', { name: 'Cancel' })).toBeFocused()
  await expectAccessible(page)
  await shot(page, 'record', 'delete')
  await page.keyboard.press('Escape')
  await expect(dialog(page)).toHaveCount(0)
  await expect(button(page, 'Delete')).toBeFocused()

  await button(page, 'Delete').click()
  await dialog(page).getByRole('button', { name: 'Move to trash' }).click()

  await expect(heading(page, 'Products')).toBeFocused()
  await expect(notice(page, '“Percale sheet set” is in the trash.')).toBeVisible()
  expect(new URL(page.url()).pathname).toBe('/admin/products')
  expect((await page.request.get(`${ownServer}/admin/api/v1/resources/products/records/2`)).status()).toBe(404)
})

test('a category in use can’t be deleted, in words', async ({ page, ownServer, problems }) => {
  problems.allowConsole(/status of 422/)
  await open(page, ownServer, '/categories/1')

  await button(page, 'Delete').click()
  await dialog(page).getByRole('button', { name: 'Delete' }).click()

  await expect(dialog(page).getByRole('alert')).toHaveText("Other records use this one, so it can't be deleted.")
  await expectAccessible(page)
  await dialog(page).getByRole('button', { name: 'Cancel' }).click()
  await expect(heading(page, 'Kitchen')).toBeVisible()
})

test('two people edit one product', async ({ page, ownServer, browser, problems }) => {
  problems.allowConsole(/status of 409/)
  const context = await browser.newContext()
  const other = await context.newPage()
  await open(page, ownServer)
  await open(other, ownServer)
  const theyRename = async (to: string) => {
    await other.reload()
    await name(other).fill(to)
    await button(other, 'Save').click()
    await expect(notice(other, 'Changes saved.')).toBeVisible()
  }

  // Different fields merge.
  await theyRename('From them')
  await page.getByRole('tab', { name: 'Stock' }).click()
  await page.getByRole('textbox', { name: /^Stock/ }).fill('77')
  await button(page, 'Save').click()

  await expect(notice(page, 'Someone else changed Name. Check it and press Save again.')).toBeVisible()
  await expect(dialog(page)).toHaveCount(0)
  await page.getByRole('tab', { name: 'Details' }).click()
  await expect(name(page)).toHaveValue('From them')
  await button(page, 'Save').click()
  await expect(notice(page, 'Changes saved.')).toBeVisible()
  expect((await record(page, ownServer, 1)).stock?.value).toBe('77')

  // The same field asks, and theirs can win.
  await theyRename('Theirs first')
  await name(page).fill('Mine first')
  await button(page, 'Save').click()

  await expect(dialog(page)).toContainText('Mine first')
  await expect(dialog(page)).toContainText('Theirs first')
  // The last save's notice doesn't stand over this one.
  await expect(page.getByText('Changes saved.')).toHaveCount(0)
  await expectAccessible(page)
  await shot(page, 'record', 'conflict')
  await dialog(page).getByRole('button', { name: 'Use theirs' }).click()
  await expect(name(page)).toHaveValue('Theirs first')

  // Or mine.
  await theyRename('Theirs again')
  await name(page).fill('Mine again')
  await button(page, 'Save').click()
  await dialog(page).getByRole('button', { name: 'Keep mine' }).click()
  await expect(name(page)).toHaveValue('Mine again')
  expect((await record(page, ownServer, 1)).name?.value).toBe('Theirs again')
  await button(page, 'Save').click()

  await expect(notice(page, 'Changes saved.')).toBeVisible()
  expect((await record(page, ownServer, 1)).name?.value).toBe('Mine again')
  await context.close()
})

test('a record someone else deleted keeps the form, and says so', async ({ page, ownServer, problems }) => {
  problems.allowConsole(/status of 404/)
  await open(page, ownServer)
  await name(page).fill('Too late')
  const removed = await page.request.delete(`${ownServer}/admin/api/v1/resources/products/records/1`, {
    headers: { 'Sec-Fetch-Site': 'same-origin' },
  })
  expect(removed.status()).toBe(204)

  await button(page, 'Save').click()

  await expect(page.getByRole('alert')).toContainText('This record was deleted by someone else.')
  await expect(name(page)).toHaveValue('Too late')
})

test('leaving with changes asks once', async ({ page, ownServer }) => {
  await open(page, ownServer, '/products')
  await edit(page, 'Cast iron skillet')
  await name(page).fill('Changed')
  const stays = async () => {
    await expect(dialog(page)).toContainText('Leave without saving?')
    await dialog(page).getByRole('button', { name: 'Stay' }).click()
    await expect(dialog(page)).toHaveCount(0)
    expect(new URL(page.url()).pathname).toBe('/admin/products/1/edit')
    await expect(name(page)).toHaveValue('Changed')
  }

  await crumb(page, 'Products').click()
  await expect(dialog(page)).toHaveCount(1)
  await expectAccessible(page)
  await shot(page, 'record', 'leave')
  await stays()

  await page.goBack()
  await stays()

  const asked = page.waitForEvent('dialog')
  await page.evaluate(() => void setTimeout(() => location.reload()))
  const prompt = await asked
  expect(prompt.type()).toBe('beforeunload')
  await prompt.dismiss()
  await expect(name(page)).toHaveValue('Changed')

  await page.goBack()
  await dialog(page).getByRole('button', { name: 'Leave' }).click()
  // Back leads to where the form was opened from.
  await expect(page.getByRole('main').getByRole('link', { name: 'Edit', exact: true })).toBeVisible()
  expect(new URL(page.url()).pathname).toBe('/admin/products/1')
  await crumb(page, 'Products').click()

  await edit(page, 'Cast iron skillet')
  await name(page).fill('Changed')
  await crumb(page, 'Products').click()
  await dialog(page).getByRole('button', { name: 'Leave' }).click()
  await expect(heading(page, 'Products')).toBeVisible()

  await edit(page, 'Cast iron skillet')
  await name(page).fill('Kept')
  await button(page, 'Save').click()
  await expect(notice(page, 'Changes saved.')).toBeVisible()
  await crumb(page, 'Products').click()
  await expect(heading(page, 'Products')).toBeVisible()
})

test('creating and deleting never ask', async ({ page, ownServer }) => {
  await open(page, ownServer, '/products/new')
  await name(page).fill('Ash stool')
  await page.getByRole('combobox', { name: 'Status' }).selectOption('live')
  await button(page, 'Create').click()
  await expect(heading(page, 'Ash stool')).toBeVisible()
  await page.getByRole('main').getByRole('link', { name: 'Edit', exact: true }).click()

  await name(page).fill('Changed, then deleted')
  await button(page, 'Delete').click()
  await dialog(page).getByRole('button', { name: 'Move to trash' }).click()

  await expect(heading(page, 'Products')).toBeVisible()
  await expect(dialog(page)).toHaveCount(0)
})

test('a session that ends while editing loses nothing', async ({ page, ownServer, context, problems }) => {
  problems.allowConsole(/status of 40[13]/)
  await open(page, ownServer)
  await name(page).fill('Still here')
  await context.clearCookies()

  await button(page, 'Save').click()

  await expect(ended(page)).toBeVisible()
  await expectAccessible(page)
  await shot(page, 'record', 'session_ended')
  await page.keyboard.press('Escape')
  await page.keyboard.press('Escape')
  await expect(ended(page)).toBeVisible()
  await ended(page).getByRole('button', { name: 'Continue' }).click()
  await expect(ended(page)).toContainText('You’re not signed in yet.')

  await signIn(page, 'admin', ownServer)
  await ended(page).getByRole('button', { name: 'Continue' }).click()

  await expect(ended(page)).toHaveCount(0)
  await expect(name(page)).toHaveValue('Still here')
  await button(page, 'Save').click()
  await expect(notice(page, 'Changes saved.')).toBeVisible()
})

test('a stale token is renewed before going on', async ({ page, ownServer, problems }) => {
  problems.allowConsole(/status of 403/)
  await open(page, ownServer)
  let stale = true
  const tokens: string[] = []
  await page.route('**/resources/products/records/1', async (route) => {
    if (!saving(route.request())) {
      return route.continue()
    }
    tokens.push(route.request().headers()['x-csrf-token'] ?? '')
    if (stale) {
      stale = false

      return route.fulfill({ status: 403, headers: { 'X-CSRF-Error': 'token-mismatch' }, json: { message: 'CSRF token mismatch.' } })
    }
    await route.continue()
  })
  await page.evaluate(() => document.querySelector('meta[name="csrf-token"]')!.setAttribute('content', 'old'))
  await name(page).fill('Still here')
  await button(page, 'Save').click()

  await ended(page).getByRole('button', { name: 'Continue' }).click()
  await expect(ended(page)).toHaveCount(0)
  await button(page, 'Save').click()

  await expect(notice(page, 'Changes saved.')).toBeVisible()
  expect(tokens[0]).toBe('old')
  expect(tokens.at(-1)).not.toBe('old')
})

test('another user signing in doesn’t see the form', async ({ page, ownServer, context, problems }) => {
  problems.allowConsole(/status of 401/)
  await open(page, ownServer)
  await name(page).fill('Private words')
  await context.clearCookies()
  await button(page, 'Save').click()
  await expect(ended(page)).toBeVisible()

  await signIn(page, 'support', ownServer)
  const reloaded = page.waitForEvent('load')
  await ended(page).getByRole('button', { name: 'Continue' }).click()
  await reloaded

  await expect(page.getByRole('heading', { level: 1 })).toBeVisible()
  await expect(page.getByText('Private words')).toHaveCount(0)
  await expect(page.locator('input[value="Private words"]')).toHaveCount(0)
})

test('a failed save keeps the form', async ({ page, ownServer, problems }) => {
  problems.allowConsole(/status of 500|ERR_|Failed to load resource|NetworkError|access control|Could not connect/)
  await open(page, ownServer)
  let answer: 'offline' | 'broken' | 'slow' = 'offline'
  let release = () => {}
  await page.route('**/resources/products/records/1', async (route) => {
    if (!saving(route.request())) {
      return route.continue()
    }
    if (answer === 'offline') {
      return route.abort('connectionrefused')
    }
    if (answer === 'broken') {
      return route.fulfill({ status: 500, json: { message: 'Server Error' } })
    }
    await new Promise<void>((resolve) => (release = resolve))
    await route.continue()
  })
  await name(page).fill('Kept text')

  await button(page, 'Save').click()
  await expect(page.getByRole('alert')).toContainText('The changes weren’t saved.')
  await expect(name(page)).toHaveValue('Kept text')

  answer = 'broken'
  await button(page, 'Save').click()
  await expect(page.getByRole('alert')).toContainText('Server Error')
  await expect(name(page)).toHaveValue('Kept text')

  answer = 'slow'
  await button(page, 'Save').click()
  await expect(button(page, 'Save')).toHaveAttribute('aria-disabled', 'true')
  await expect(name(page)).toHaveValue('Kept text')
  release()

  await expect(notice(page, 'Changes saved.')).toBeVisible()
})

test('saving a new name leaves the focus where it was', async ({ page, ownServer }) => {
  await open(page, ownServer, '/products')
  await edit(page, 'Cast iron skillet')
  await name(page).fill('Renamed')

  await name(page).press('Enter')

  await expect(heading(page, 'Renamed')).toBeVisible()
  await expect(notice(page, 'Changes saved.')).toBeVisible()
  await expect(name(page)).toBeFocused()
})
