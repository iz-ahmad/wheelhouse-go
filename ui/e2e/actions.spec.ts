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
const rowMenu = (page: Page, record: string) => button(page, `Actions for ${record}`)
const items = (page: Page) => page.getByRole('menu').getByRole('menuitem')
const running = (request: Request) => request.method() === 'POST' && request.url().includes('/actions/')

// Product 4, the Jute rug, is a draft with 39 in stock. Product 1 is sold out.
async function open(page: Page, server: string, path = '/products/4/edit', who: 'admin' | 'support' = 'admin') {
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
  // The question names the record for those who only hear it.
  await expect(dialog(page)).toHaveAccessibleDescription(/Jute rug.*Archived products/)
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
  await shot(page, 'actions', 'form_error')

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

  await page.goto(`${ownServer}/admin/products/4/edit`)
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

test('a row’s menu offers what this person may do', async ({ page, ownServer }) => {
  await open(page, ownServer, '/products')

  await rowMenu(page, 'Jute rug').click()

  await expect(items(page)).toHaveText(['Publish', 'Move to category', 'Restock', 'Archive', 'Delete'])
  await expectAccessible(page)
  await shot(page, 'actions', 'row')

  await open(page, ownServer, '/products', 'support')
  await rowMenu(page, 'Jute rug').click()
  await expect(items(page)).toHaveText(['Publish', 'Move to category', 'Restock', 'Delete'])

  await page.goto(`${ownServer}/admin/users`)
  await rowMenu(page, 'Ada Admin').click()
  await expect(items(page)).toHaveText(['Nothing to do here'])
  await expect(items(page)).toBeDisabled()
})

test('a click on the menu doesn’t open the record', async ({ page, ownServer }) => {
  await page.route('**/api/v1/resources/products/records/4', async (route) => {
    await new Promise((done) => setTimeout(done, 800))
    await route.continue()
  })
  await open(page, ownServer, '/products')

  await rowMenu(page, 'Jute rug').click()
  await expect(items(page)).toHaveText(['Loading…'])
  await item(page, 'Publish').click()

  await expect(notice(page, 'Publish: done.')).toBeVisible()
  await expect(page.getByRole('heading', { level: 1, name: 'Products' })).toBeVisible()
  expect(new URL(page.url()).pathname).toBe('/admin/products')
  await expect(page.getByRole('row').filter({ hasText: 'Jute rug' })).toContainText('Live')
  await expect(rowMenu(page, 'Jute rug')).toBeFocused()
})

test('a row’s action asks about its record', async ({ page, ownServer }) => {
  await open(page, ownServer, '/products')

  await rowMenu(page, 'Jute rug').click()
  await item(page, 'Restock').click()
  await expect(dialog(page)).toContainText('Jute rug')
  await arrived(page).fill('2')
  await arrived(page).press('Enter')

  await expect(notice(page, 'Restock: done.')).toBeVisible()
  expect((await values(page, ownServer)).stock?.value).toBe('41')
  await expect(rowMenu(page, 'Jute rug')).toBeFocused()
})

test('a row deletes its record after a question', async ({ page, ownServer }) => {
  await open(page, ownServer, '/products')

  await rowMenu(page, 'Jute rug').click()
  await item(page, 'Delete').click()
  await expect(dialog(page)).toContainText('Jute rug')
  await confirm(page, 'Cancel').click()
  await expect(rowMenu(page, 'Jute rug')).toBeFocused()

  await rowMenu(page, 'Jute rug').click()
  await item(page, 'Delete').click()
  await confirm(page, 'Move to trash').click()

  await expect(notice(page, '“Jute rug” is in the trash.')).toBeVisible()
  await expect(rowMenu(page, 'Jute rug')).toHaveCount(0)
  await expect(page.getByRole('region', { name: 'Products' })).toBeFocused()
})

test('no actions shows no column', async ({ page, ownServer }) => {
  await page.route('**/api/v1/resources/categories', async (route) => {
    const response = await route.fetch()
    await route.fulfill({ response, json: { ...((await response.json()) as object), actions: [], can_delete: false } })
  })
  await open(page, ownServer, '/categories')

  await expect(page.getByRole('row').nth(1)).toBeVisible()
  await expect(page.getByRole('button', { name: /^Actions for / })).toHaveCount(0)
  await expect(page.getByRole('columnheader', { name: 'Actions' })).toHaveCount(0)
})

const paletteDialog = (page: Page) => page.getByRole('dialog', { name: 'Search pages and records' })
const option = (page: Page, label: RegExp) => paletteDialog(page).getByRole('option', { name: label })

async function summon(page: Page, text: string) {
  await page.keyboard.press('Control+k')
  await paletteDialog(page).getByRole('combobox', { name: 'Search' }).fill(text)
}

test('a page action from the palette asks on its list', async ({ page, ownServer }) => {
  await open(page, ownServer, '/customers')

  await summon(page, 'sold out')
  await expect(paletteDialog(page).getByRole('group', { name: 'Actions' })).toBeVisible()
  await shot(page, 'actions', 'palette')
  await option(page, /^Archive sold out/).click()

  await expect(dialog(page)).toContainText('Every product with none in stock will be archived.')
  await expect(confirm(page, 'Cancel')).toBeFocused()
  expect(new URL(page.url()).pathname).toBe('/admin/products')
  await confirm(page, 'Cancel').click()
  await expect(page.getByRole('heading', { level: 1, name: 'Products' })).toBeFocused()

  // On its own list too.
  await summon(page, 'sold out')
  await option(page, /^Archive sold out/).click()
  await confirm(page, 'Archive sold out').click()
  await expect(notice(page, '1 sold-out product archived.')).toBeVisible()
})

test('reload and Back don’t start it again', async ({ page, ownServer }) => {
  await open(page, ownServer, '/customers')
  const made = requests(page)
  await summon(page, 'sold out')
  await option(page, /^Archive sold out/).click()
  await expect(dialog(page)).toBeVisible()

  await page.reload()
  await expect(page.getByRole('table')).toBeVisible()
  await expect(dialog(page)).toHaveCount(0)
  await page.getByRole('link', { name: 'Jute rug' }).click()
  await expect(page.getByRole('heading', { level: 1, name: 'Jute rug' })).toBeVisible()
  await page.goBack()

  await expect(page.getByRole('table')).toBeVisible()
  await expect(dialog(page)).toHaveCount(0)
  expect(made).toHaveLength(0)
})

test('New product from the palette', async ({ page, ownServer }) => {
  await open(page, ownServer, '/customers')

  await summon(page, 'new prod')
  await option(page, /^New product/).click()

  await expect(page.getByRole('heading', { level: 1, name: 'New product' })).toBeVisible()
  expect(new URL(page.url()).pathname).toBe('/admin/products/new')

  await open(page, ownServer, '/customers', 'support')
  await summon(page, 'sold out')
  await expect(paletteDialog(page).getByRole('status')).toContainText('Nothing found')
  await expect(option(page, /^Archive sold out/)).toHaveCount(0)
})

// Makes the action take the record away, as one that deletes or moves it would.
async function removes(page: Page, server: string, action: string, answer = { message: 'Gone.', to: '' }) {
  await page.route(`**/records/4/actions/${action}`, async (route) => {
    const deleted = await page.request.delete(`${server}/admin/api/v1/resources/products/records/4`, {
      headers: { 'Sec-Fetch-Site': 'same-origin' },
    })
    expect(deleted.status()).toBe(204)
    await route.fulfill({ json: answer })
  })
}

// A promise to hold an answer back with.
function gate() {
  let release = () => {}
  const opened = new Promise<void>((resolve) => (release = resolve))

  return { opened, release: () => release() }
}

for (const [action, asks] of [
  ['Publish', false],
  ['Archive', true],
] as const) {
  test(`${action} taking its record away goes back to the list and says so`, async ({ page, ownServer, problems }) => {
    problems.allowConsole(/status of 404/)
    await open(page, ownServer)
    await removes(page, ownServer, action.toLowerCase())

    await act(page, action)
    if (asks) await confirm(page, action).click()

    await expect(page.getByRole('heading', { level: 1, name: 'Products' })).toBeFocused()
    await expect(notice(page, 'Gone.')).toBeVisible()
    await expect(page).toHaveURL(/\/admin\/products$/)
  })
}

test('an action that takes its record away still leads where it says', async ({ page, ownServer, problems }) => {
  problems.allowConsole(/status of 404/)
  await open(page, ownServer)
  await removes(page, ownServer, 'archive', { message: 'Moved.', to: 'categories' })

  await act(page, 'Archive')
  await confirm(page, 'Archive').click()

  await expect(page.getByRole('heading', { level: 1, name: 'Categories' })).toBeFocused()
  await expect(notice(page, 'Moved.')).toBeVisible()
})

test('what was typed stays when an action takes the record away', async ({ page, ownServer, problems }) => {
  problems.allowConsole(/status of 404/)
  await open(page, ownServer)
  await name(page).fill('Round jute rug')
  await removes(page, ownServer, 'publish')

  await act(page, 'Publish')

  await expect(notice(page, 'Gone. Your unsaved changes can’t be saved.')).toBeVisible()
  await expect(name(page)).toHaveValue('Round jute rug')
})

test('what was typed stays when an action locks the record', async ({ page, ownServer }) => {
  await open(page, ownServer)
  await name(page).fill('Round jute rug')
  let locked = false
  await page.route('**/products/records/4', async (route) => {
    if (!locked) return route.continue()
    const response = await route.fetch()
    await route.fulfill({ response, json: { ...((await response.json()) as object), can_update: false } })
  })
  await page.route('**/actions/publish', async (route) => {
    locked = true
    await route.continue()
  })

  await act(page, 'Publish')

  await expect(notice(page, 'Publish: done. Your unsaved changes can’t be saved.')).toBeVisible()
  await expect(name(page)).toHaveValue('Round jute rug')
})

test('pressing the dialog’s button again as it closes runs nothing', async ({ page, ownServer }) => {
  await open(page, ownServer)
  const made = requests(page)
  await act(page, 'Restock')
  await arrived(page).fill('5')
  const answered = page.waitForResponse(/actions\/restock$/)

  await confirm(page, 'Restock').click()
  await answered
  // The dialog is still moving out.
  await confirm(page, 'Restock')
    .evaluate((found: HTMLElement) => found.click(), undefined, { timeout: 500 })
    .catch(() => {})

  await expect(dialog(page)).toHaveCount(0)
  await expect(notice(page, 'Restock: done.')).toBeVisible()
  expect(made).toHaveLength(1)
})

test('an action that fails after its page is left still says so', async ({ page, ownServer, problems }) => {
  problems.allowConsole(/status of 422/)
  await open(page, ownServer, '/products')
  await page.getByRole('link', { name: 'Jute rug' }).click()
  const answer = gate()
  await page.route('**/actions/archive', async (route) => {
    await answer.opened
    await route.fulfill({ status: 422, json: { message: 'Not today.', errors: {} } })
  })
  await act(page, 'Archive')
  await confirm(page, 'Archive').click()

  await page.goBack()
  await expect(page.getByRole('heading', { level: 1, name: 'Products' })).toBeVisible()
  answer.release()

  await expect(notice(page, 'Archive: Not today.')).toBeVisible()
})

test('a slow action says it is working, and leaves the others usable', async ({ page, ownServer }) => {
  await open(page, ownServer, '/products')
  const answer = gate()
  await page.route('**/records/4/actions/publish', async (route) => {
    await answer.opened
    await route.continue()
  })
  const made = requests(page)

  await rowMenu(page, 'Jute rug').click()
  await item(page, 'Publish').click()
  await expect(notice(page, 'Publish: working…')).toBeVisible()
  // The same again does nothing while it runs.
  await rowMenu(page, 'Jute rug').click()
  await item(page, 'Publish').click()
  await rowMenu(page, 'Cast iron skillet').click()
  // The first menu may still be moving out.
  await page.getByRole('menu', { name: 'Actions for Cast iron skillet' }).getByRole('menuitem', { name: 'Restock' }).click()
  await expect(arrived(page)).toBeFocused()
  await confirm(page, 'Cancel').click()
  answer.release()

  await expect(notice(page, 'Publish: done.')).toBeVisible()
  expect(made).toHaveLength(1)
})

test('a row’s menu shows nothing out of date while it looks again', async ({ page, ownServer }) => {
  await open(page, ownServer, '/products')
  await rowMenu(page, 'Jute rug').click()
  await item(page, 'Publish').click()
  await expect(notice(page, 'Publish: done.')).toBeVisible()
  const answer = gate()
  await page.route('**/products/records/4', async (route) => {
    await answer.opened
    await route.continue()
  })

  await rowMenu(page, 'Jute rug').click()

  await expect(items(page)).toHaveText(['Loading…'])
  answer.release()
  await expect(item(page, 'Restock')).toBeVisible()
  await expect(item(page, 'Publish')).toHaveCount(0)
})

test('after deleting the only record found, focus is on the page', async ({ page, ownServer }) => {
  await open(page, ownServer, '/products?search=Jute')

  await rowMenu(page, 'Jute rug').click()
  await item(page, 'Delete').click()
  await confirm(page, 'Move to trash').click()

  await expect(page.getByRole('table').locator('tbody').getByRole('row')).toHaveCount(0)
  await expect(dialog(page)).toHaveCount(0)
  await expect(page.getByRole('heading', { level: 1, name: 'Products' })).toBeFocused()
})
