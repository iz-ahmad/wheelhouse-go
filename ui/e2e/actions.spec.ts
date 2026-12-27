import type { Page, Request } from '@playwright/test'
import { expect, expectAccessible, shot, signIn, test } from './fixtures'

const button = (page: Page, name: string) => page.getByRole('button', { name, exact: true })
const item = (page: Page, name: string) => page.getByRole('menuitem', { name, exact: true })
const dialog = (page: Page) => page.getByRole('alertdialog')
const confirm = (page: Page, name: string) => dialog(page).getByRole('button', { name, exact: true })
const notice = (page: Page, text: string | RegExp) => page.getByRole('status').filter({ hasText: text })
const name = (page: Page) => page.getByRole('textbox', { name: /^Name/ })
const status = (page: Page) => page.getByRole('combobox', { name: /^Status/ })
const arrived = (page: Page) => dialog(page).getByRole('textbox', { name: /^How many arrived/ })
const ended = (page: Page) => page.getByRole('dialog', { name: 'Your session ended' })
const running = (request: Request) => request.method() === 'POST' && request.url().includes('/actions/')

// Product 4, the Jute rug, is a draft with 39 in stock. Product 1 is sold out.
async function open(page: Page, server: string, path = '/products/4', who: 'admin' | 'support' = 'admin') {
  await signIn(page, who, server)
  await page.goto(`${server}/admin${path}`)
  await expect(page.getByRole('heading', { level: 1 })).toBeVisible()
}

async function act(page: Page, action: string) {
  await button(page, 'Actions').click()
  await item(page, action).click()
}

async function values(page: Page, server: string, key = 4): Promise<Record<string, { value: string | null }>> {
  const response = await page.request.get(`${server}/admin/api/v1/resources/products/records/${key}`)
  expect(response.status()).toBe(200)

  return ((await response.json()) as { values: Record<string, { value: string | null }> }).values
}

function requests(page: Page): Request[] {
  const made: Request[] = []
  page.on('request', (request) => running(request) && made.push(request))

  return made
}

test('an action without a question runs at once and says so', async ({ page, ownServer }) => {
  await open(page, ownServer)

  await act(page, 'Publish')

  await expect(notice(page, 'Publish: done.')).toBeVisible()
  await expect(dialog(page)).toHaveCount(0)
  await expect(status(page)).toHaveValue('live')
  await button(page, 'Actions').click()
  await expect(item(page, 'Restock')).toBeVisible()
  await expect(item(page, 'Publish')).toHaveCount(0)
  await shot(page, 'actions', 'menu')
})

test('a dangerous action asks first, and Cancel runs nothing', async ({ page, ownServer }) => {
  await open(page, ownServer)
  const made = requests(page)

  await act(page, 'Archive')

  await expect(dialog(page)).toContainText('Archive')
  await expect(dialog(page)).toContainText('Jute rug')
  await expect(dialog(page)).toContainText('Archived products are no longer for sale.')
  await expect(confirm(page, 'Cancel')).toBeFocused()
  await expectAccessible(page)
  await shot(page, 'actions', 'question')
  await page.keyboard.press('Escape')
  await expect(dialog(page)).toHaveCount(0)
  await expect(button(page, 'Actions')).toBeFocused()
  expect(made).toHaveLength(0)

  await act(page, 'Archive')
  await confirm(page, 'Archive').click()

  await expect(notice(page, 'Archive: done.')).toBeVisible()
  await expect(dialog(page)).toHaveCount(0)
  await expect(status(page)).toHaveValue('archived')
})

test('an action’s form checks its fields and keeps what was typed', async ({ page, ownServer, problems }) => {
  problems.allowConsole(/status of 422/)
  await open(page, ownServer)

  await act(page, 'Restock')

  await expect(arrived(page)).toBeFocused()
  await arrived(page).fill('0')
  await confirm(page, 'Restock').click()
  await expect(arrived(page)).toHaveAttribute('aria-invalid', 'true')
  await expect(arrived(page)).toBeFocused()
  await expect(arrived(page)).toHaveValue('0')
  await expect(arrived(page)).toHaveAccessibleDescription(/at least 1/)
  await expectAccessible(page)
  await shot(page, 'actions', 'form-error')

  await arrived(page).fill('5')
  await arrived(page).press('Enter')

  await expect(dialog(page)).toHaveCount(0)
  await expect(notice(page, 'Restock: done.')).toBeVisible()
  expect((await values(page, ownServer)).stock?.value).toBe('44')
})

test('an action’s form picks a related record', async ({ page, ownServer }) => {
  await open(page, ownServer)

  await act(page, 'Move to category')
  await dialog(page).getByRole('combobox', { name: /^Category/ }).click()
  await page.getByRole('option', { name: 'Pantry' }).click()
  await shot(page, 'actions', 'form')
  await confirm(page, 'Move to category').click()

  await expect(notice(page, 'Move to category: done.')).toBeVisible()
  expect((await values(page, ownServer)).category?.value).toBe('8')
})

test('a refused action says why in the dialog', async ({ page, ownServer, problems }) => {
  problems.allowConsole(/status of 422/)
  await open(page, ownServer)
  await act(page, 'Archive')
  // Someone else gets there first.
  const first = await page.request.post(`${ownServer}/admin/api/v1/resources/products/records/4/actions/archive`, {
    headers: { 'Sec-Fetch-Site': 'same-origin' },
    data: {},
  })
  expect(first.status()).toBe(200)

  await confirm(page, 'Archive').click()

  await expect(dialog(page).getByRole('alert')).toHaveText('This no longer applies to the record.')
  await expectAccessible(page)
  await shot(page, 'actions', 'refused')
  await confirm(page, 'Cancel').click()
  await expect(dialog(page)).toHaveCount(0)
  await expect(status(page)).toHaveValue('archived')
})

test('a session that ends during an action loses nothing', async ({ page, ownServer, problems }) => {
  problems.allowConsole(/status of (401|403|419)/)
  await open(page, ownServer)
  await act(page, 'Restock')
  await arrived(page).fill('7')
  await page.context().clearCookies()

  await arrived(page).press('Enter')

  await expect(ended(page)).toBeVisible()
  // Escape on the cover leaves what is under it.
  await page.keyboard.press('Escape')
  await signIn(page, 'admin', ownServer)
  await ended(page).getByRole('button', { name: 'Continue' }).click()
  await expect(ended(page)).toHaveCount(0)
  await expect(arrived(page)).toHaveValue('7')

  await confirm(page, 'Restock').click()

  await expect(notice(page, 'Restock: done.')).toBeVisible()
  expect((await values(page, ownServer)).stock?.value).toBe('46')
})

test('a double click runs it once', async ({ page, ownServer }) => {
  await open(page, ownServer)
  const made = requests(page)
  await page.route('**/actions/archive', async (route) => {
    await new Promise((done) => setTimeout(done, 500))
    await route.continue()
  })

  await act(page, 'Archive')
  await confirm(page, 'Archive').dblclick()

  await expect(notice(page, 'Archive: done.')).toBeVisible()
  expect(made).toHaveLength(1)
})

test('an action can open another page', async ({ page, ownServer }) => {
  await open(page, ownServer)
  let to = 'categories'
  await page.route('**/actions/publish', (route) => route.fulfill({ json: { message: 'Published.', to } }))

  await act(page, 'Publish')

  await expect(page.getByRole('heading', { level: 1, name: 'Categories' })).toBeFocused()
  await expect(notice(page, 'Published.')).toBeVisible()

  // A path of the site is loaded anew.
  await page.goBack()
  to = '/admin/suppliers'
  await page.evaluate(() => Object.assign(window, { stayed: true }))
  await act(page, 'Publish')

  await expect(page.getByRole('heading', { level: 1, name: 'Suppliers' })).toBeVisible()
  expect(await page.evaluate(() => 'stayed' in window)).toBe(false)
})

test('an action leaves unsaved changes in the form alone', async ({ page, ownServer }) => {
  await open(page, ownServer)
  await name(page).fill('Round jute rug')

  await act(page, 'Publish')
  await expect(notice(page, 'Publish: done.')).toBeVisible()
  await expect(status(page)).toHaveValue('live')
  await expect(name(page)).toHaveValue('Round jute rug')

  // A dialog that closes doesn't let the form's changes go.
  await act(page, 'Restock')
  await arrived(page).fill('2')
  await confirm(page, 'Cancel').click()
  await expect(dialog(page)).toHaveCount(0)
  await page.getByRole('navigation', { name: 'Breadcrumb' }).getByRole('link', { name: 'Products' }).click()
  await expect(dialog(page)).toContainText('Leave')
  await page.keyboard.press('Escape')
  await expect(dialog(page)).toHaveCount(0)

  await button(page, 'Save').click()

  await expect(notice(page, 'Changes saved.')).toBeVisible()
  const saved = await values(page, ownServer)
  expect([saved.name?.value, saved.status?.value]).toEqual(['Round jute rug', 'live'])
})

test('only the keyboard', async ({ page, ownServer }) => {
  await open(page, ownServer)

  await button(page, 'Actions').focus()
  await page.keyboard.press('Enter')
  await expect(item(page, 'Publish')).toBeFocused()
  await page.keyboard.press('ArrowDown')
  await page.keyboard.press('ArrowDown')
  await expect(item(page, 'Restock')).toBeFocused()
  await page.keyboard.press('Enter')
  await expect(arrived(page)).toBeFocused()
  await page.keyboard.type('3')
  await page.keyboard.press('Enter')

  await expect(notice(page, 'Restock: done.')).toBeVisible()
  await expect(button(page, 'Actions')).toBeFocused()
})

test('the list’s header runs a page action for those who may', async ({ page, ownServer }) => {
  await open(page, ownServer, '/products')

  await button(page, 'Archive sold out').click()
  await expect(dialog(page)).toContainText('Every product with none in stock will be archived.')
  await shot(page, 'actions', 'page')
  await confirm(page, 'Archive sold out').click()

  await expect(notice(page, '1 sold-out product archived.')).toBeVisible()
  expect((await values(page, ownServer, 1)).status?.value).toBe('archived')
})

test('nothing is offered that the person may not do', async ({ page, ownServer }) => {
  await open(page, ownServer, '/products', 'support')
  await expect(page.getByRole('table')).toBeVisible()
  await expect(button(page, 'Archive sold out')).toHaveCount(0)

  await page.goto(`${ownServer}/admin/products/4`)
  await button(page, 'Actions').click()
  await expect(item(page, 'Publish')).toBeVisible()
  await expect(item(page, 'Archive')).toHaveCount(0)

  await page.goto(`${ownServer}/admin/categories/1`)
  await expect(page.getByRole('heading', { level: 1, name: 'Kitchen' })).toBeVisible()
  await expect(button(page, 'Actions')).toHaveCount(0)
})

test('a menu asked for before its script arrives starts on its first item', async ({ page, ownServer }) => {
  await page.route('**/assets/ActionMenu-*', async (route) => {
    await new Promise((done) => setTimeout(done, 800))
    await route.continue()
  })
  await open(page, ownServer)

  await button(page, 'Actions').focus()
  await page.keyboard.press('Enter')

  await expect(item(page, 'Publish')).toBeFocused()
})
