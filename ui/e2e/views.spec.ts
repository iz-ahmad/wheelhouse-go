import type { Page } from '@playwright/test'
import { expect, expectAccessible, settled, shot, signIn, test } from './fixtures'

const rows = (page: Page) => page.getByRole('table').locator('tbody').getByRole('row')
const count = (page: Page) => page.getByRole('status').filter({ hasText: /\d/ })
const heading = (page: Page, name: string) => page.getByRole('columnheader', { name })
const viewsButton = (page: Page) => page.locator('button[data-views]')
const menu = (page: Page) => page.getByRole('menu')
const columnsButton = (page: Page) => page.getByRole('button', { name: 'Columns' })
const columnPanel = (page: Page) => page.getByRole('dialog', { name: 'Columns' })
const column = (page: Page, name: string) => columnPanel(page).getByRole('checkbox', { name, exact: true })
const notice = (page: Page, text: string) => page.getByRole('status').getByText(text)
const search = (page: Page) => new URL(page.url()).search

const lowStock = '/admin/products?search=set&tab=live&sort=price&filter=stock:..60'

async function open(page: Page, server: string, path = '/admin/products') {
  await signIn(page, 'admin', server)
  await page.goto(`${server}${path}`)
  await expect(rows(page).first()).toBeVisible()
}

async function menuItem(page: Page, name: string) {
  await viewsButton(page).click()
  await expect(menu(page)).toBeVisible()
  await settled(page)

  // A view is one of several to choose from, and the rest are actions.
  return menu(page).getByRole('menuitemradio', { name, exact: true }).or(menu(page).getByRole('menuitem', { name, exact: true }))
}

async function save(page: Page, name: string) {
  await (await menuItem(page, 'Save this view…')).click()
  const dialog = page.getByRole('dialog', { name: 'Save this view' })
  await dialog.getByRole('textbox', { name: 'Name' }).fill(name)
  await dialog.getByRole('button', { name: 'Save' }).click()

  return dialog
}

async function showColumns(page: Page) {
  await columnsButton(page).click()
  await expect(columnPanel(page)).toBeVisible()
  await settled(page)
}

test('a view brings back its tab, filters, search and order', async ({ page, browser, ownServer }) => {
  await open(page, ownServer, lowStock)
  await expect(count(page)).toContainText(/of \d+/)
  const found = await count(page).textContent()
  const address = search(page)

  await expect(await save(page, 'Sets running low')).toHaveCount(0)

  await expect(notice(page, 'View saved.')).toBeVisible()
  await expect(viewsButton(page)).toHaveText('Sets running low')
  // The name alone wouldn't say what the button is.
  await expect(viewsButton(page)).toHaveAccessibleName('Views: Sets running low')
  await page.goto(`${ownServer}/admin/products?page=2`)
  await expect(viewsButton(page)).toHaveText('Views')
  const item = await menuItem(page, 'Sets running low')
  await expectAccessible(page)
  await shot(page, 'views', 'menu')
  await item.click()
  await expect(count(page)).toHaveText(found!)
  const asked = (query: string) => [...new URLSearchParams(query)].map(String).sort()
  expect(asked(search(page))).toEqual(asked(address))
  await page.reload()
  await expect(viewsButton(page)).toHaveText('Sets running low')

  const elsewhere = await browser.newPage()
  await open(elsewhere, ownServer)
  await (await menuItem(elsewhere, 'Sets running low')).click()
  await expect(count(elsewhere)).toHaveText(found!)
  await elsewhere.close()
})

test('another person doesn’t see it', async ({ page, browser, ownServer }) => {
  await open(page, ownServer)
  await expect(await save(page, 'Mine alone')).toHaveCount(0)

  const theirs = await browser.newPage()
  await signIn(theirs, 'support', ownServer)
  await theirs.goto(`${ownServer}/admin/products`)
  await expect(rows(theirs).first()).toBeVisible()
  await viewsButton(theirs).click()

  await expect(menu(theirs)).toContainText('No saved views yet.')
  await expect(menu(theirs)).not.toContainText('Mine alone')
  await theirs.close()
})

test('a view is renamed, updated and deleted', async ({ page, ownServer }) => {
  await open(page, ownServer, '/admin/products?tab=drafts')
  await expect(await save(page, 'Drafts')).toHaveCount(0)

  await (await menuItem(page, 'Rename…')).click()
  const rename = page.getByRole('dialog', { name: 'Rename view' })
  await expect(rename.getByRole('textbox', { name: 'Name' })).toHaveValue('Drafts')
  await expectAccessible(page)
  await shot(page, 'views', 'rename')
  await rename.getByRole('textbox', { name: 'Name' }).fill('Unpublished')
  await rename.getByRole('textbox', { name: 'Name' }).press('Enter')
  await expect(notice(page, 'View renamed.')).toBeVisible()
  await expect(viewsButton(page)).toHaveText('Unpublished')

  await page.getByRole('navigation', { name: 'Products' }).getByRole('link', { name: /^Live/ }).click()
  await expect(viewsButton(page)).toHaveText('Views')
  await (await menuItem(page, 'Update “Unpublished”')).click()
  await expect(notice(page, 'View updated.')).toBeVisible()
  await expect(viewsButton(page)).toHaveText('Unpublished')
  await page.goto(`${ownServer}/admin/products`)
  await (await menuItem(page, 'Unpublished')).click()
  await expect.poll(() => search(page)).toBe('?tab=live')

  await (await menuItem(page, 'Delete')).click()
  const question = page.getByRole('alertdialog', { name: 'Delete “Unpublished”?' })
  await expectAccessible(page)
  await shot(page, 'views', 'delete')
  await question.getByRole('button', { name: 'Delete' }).click()
  await expect(notice(page, 'View deleted.')).toBeVisible()
  await expect(viewsButton(page)).toHaveText('Views')
  await expect(question).toHaveCount(0)
  await expect(viewsButton(page)).toBeFocused()
  await viewsButton(page).click()
  await expect(menu(page)).toContainText('No saved views yet.')
})

test('a name that is taken says so on the input', async ({ page, ownServer, problems }) => {
  problems.allowConsole(/status of 422/)
  await open(page, ownServer)
  await expect(await save(page, 'Everything')).toHaveCount(0)

  const dialog = await save(page, 'EVERYTHING')

  const name = dialog.getByRole('textbox', { name: 'Name' })
  await expect(name).toHaveAccessibleDescription('You already have a view with this name.')
  await expect(name).toHaveAttribute('aria-invalid', 'true')
  await expect(name).toHaveValue('EVERYTHING')
  await expectAccessible(page)
  await shot(page, 'views', 'name_taken')
  await name.fill('Something else')
  await dialog.getByRole('button', { name: 'Save' }).click()
  await expect(dialog).toHaveCount(0)
})

test('chosen columns stay after a reload', async ({ page, ownServer }) => {
  await open(page, ownServer, '/admin/customers')
  await expect(heading(page, 'Added')).toHaveCount(0)

  await showColumns(page)
  await expect(column(page, 'Name')).toBeChecked()
  await expect(column(page, 'Name')).toBeDisabled()
  await expect(columnPanel(page).getByRole('button', { name: 'Reset' })).toHaveCount(0)
  const kept = page.waitForResponse((response) => response.request().method() === 'PUT' && response.url().endsWith('/columns'))
  await column(page, 'Added').check()
  await column(page, 'Email').uncheck()
  await expect(heading(page, 'Added')).toBeVisible()
  await expect(heading(page, 'Email')).toHaveCount(0)
  await expectAccessible(page)
  await shot(page, 'views', 'columns')
  expect((await kept).status()).toBe(204)

  await page.reload()
  await expect(heading(page, 'Added')).toBeVisible()
  await expect(heading(page, 'Email')).toHaveCount(0)

  await showColumns(page)
  const forgotten = page.waitForResponse((response) => response.request().method() === 'PUT' && response.url().endsWith('/columns'))
  await columnPanel(page).getByRole('button', { name: 'Reset' }).click()
  await expect(heading(page, 'Email')).toBeVisible()
  await expect(heading(page, 'Added')).toHaveCount(0)
  await forgotten
  await page.reload()
  await expect(heading(page, 'Email')).toBeVisible()
})

test('columns that can’t be saved stay for this visit and say so', async ({ page, ownServer, problems }) => {
  problems.allowConsole(/status of 500/)
  await page.route('**/resources/customers/columns', (route) => route.fulfill({ status: 500, json: { message: 'No.' } }))
  await open(page, ownServer, '/admin/customers')

  await showColumns(page)
  await column(page, 'Email').uncheck()
  await page.keyboard.press('Escape')

  await expect(notice(page, 'Your columns couldn’t be saved.')).toBeVisible()
  await expect(heading(page, 'Email')).toHaveCount(0)
  await shot(page, 'views', 'columns_not_saved')
  await rows(page).first().getByRole('link').click()
  await page.getByRole('navigation', { name: 'Breadcrumb' }).getByRole('link', { name: 'Customers' }).click()
  await expect(rows(page).first()).toBeVisible()
  await expect(heading(page, 'Email')).toHaveCount(0)
})

test('the list opens when views can’t load', async ({ page, problems }) => {
  problems.allowConsole(/status of 500/)
  await page.route('**/resources/products/views', (route) => route.fulfill({ status: 500, json: { message: 'No.' } }))
  await signIn(page, 'admin')
  await page.goto('/admin/products')

  await expect(rows(page)).toHaveCount(25)
  await expect(heading(page, 'Price')).toBeVisible()
  await viewsButton(page).click()
  await expect(menu(page)).toContainText('Saved views couldn’t be loaded.')
  await expect(menu(page).getByRole('menuitem', { name: 'Save this view…' })).toHaveCount(0)
  await expectAccessible(page)
  await shot(page, 'views', 'not_loaded')
})

test('views and columns work with the keyboard alone', async ({ page, ownServer }) => {
  await open(page, ownServer, '/admin/products?tab=drafts')

  await viewsButton(page).focus()
  await page.keyboard.press('Enter')
  await expect(menu(page)).toBeVisible()
  await settled(page)
  // The menu takes the focus a moment after it shows, and a key before that is the button's.
  await expect(page.locator('[role=menu]:focus, [role=menu] :focus')).toHaveCount(1)
  await page.keyboard.press('End')
  await expect(menu(page).getByRole('menuitem', { name: 'Save this view…' })).toBeFocused()
  await page.keyboard.press('Enter')
  const name = page.getByRole('dialog', { name: 'Save this view' }).getByRole('textbox', { name: 'Name' })
  await expect(name).toBeFocused()
  await page.keyboard.type('By keys')
  await page.keyboard.press('Enter')
  await expect(viewsButton(page)).toHaveText('By keys')
  await expect(viewsButton(page)).toBeFocused()

  await columnsButton(page).focus()
  await page.keyboard.press('Enter')
  await expect(columnPanel(page)).toBeVisible()
  await settled(page)
  const price = column(page, 'Price')
  for (let i = 0; i < 6 && !(await price.evaluate((one) => one === document.activeElement)); i++) {
    await page.keyboard.press('Tab')
  }
  await page.keyboard.press('Space')
  await expect(heading(page, 'Price')).toHaveCount(0)
  await page.keyboard.press('Escape')
  await expect(columnPanel(page)).toHaveCount(0)
  await expect(columnsButton(page)).toBeFocused()
})

test('of two views of one list, the one saved or opened is the one shown', async ({ page, ownServer }) => {
  await open(page, ownServer, '/admin/products?tab=drafts')
  await expect(await save(page, 'First')).toHaveCount(0)

  await expect(await save(page, 'Second')).toHaveCount(0)

  await expect(viewsButton(page)).toHaveText('Second')
  await (await menuItem(page, 'First')).click()
  await expect(viewsButton(page)).toHaveText('First')
  await (await menuItem(page, 'Second')).click()
  await expect(viewsButton(page)).toHaveText('Second')
})

test('a choice made before the saved ones are known can’t replace them', async ({ page, ownServer, problems }) => {
  problems.allowConsole(/status of 500/)
  await open(page, ownServer, '/admin/customers')
  await showColumns(page)
  const kept = page.waitForResponse((response) => response.request().method() === 'PUT')
  await column(page, 'Email').uncheck()
  await kept
  const writes: string[] = []
  page.on('request', (request) => request.method() === 'PUT' && writes.push(request.url()))

  let answer = () => {}
  const held = new Promise<void>((resolve) => (answer = resolve))
  await page.route('**/resources/customers/views', async (route) => {
    await held
    await route.fulfill({ status: 500, json: { message: 'No.' } })
  })
  await page.reload()
  await columnsButton(page).click()
  await expect(column(page, 'Region')).toBeDisabled()
  answer()
  await column(page, 'Region').uncheck()

  await expect(notice(page, 'Your columns couldn’t be saved.')).toBeVisible()
  await expect(heading(page, 'Region')).toHaveCount(0)
  expect(writes).toEqual([])
  await page.unroute('**/resources/customers/views')
  await page.reload()
  await expect(heading(page, 'Region')).toBeVisible()
  await expect(heading(page, 'Email')).toHaveCount(0)
})

test('a list stays put while views that failed are tried again', async ({ page, problems }) => {
  problems.allowConsole(/status of 500/)
  let asked = 0
  await page.route('**/resources/products/views', async (route) => {
    // The second answer never comes.
    if (++asked === 1) await route.fulfill({ status: 500, json: { message: 'No.' } })
  })
  await signIn(page, 'admin')
  await page.goto('/admin/products')
  await expect(rows(page)).toHaveCount(25)

  await page.evaluate(() => window.dispatchEvent(new Event('visibilitychange')))

  await expect.poll(() => asked).toBe(2)
  await expect(rows(page)).toHaveCount(25)
  await page.unrouteAll({ behavior: 'ignoreErrors' })
})

test('views already loaded stay when a refresh fails', async ({ page, ownServer, problems }) => {
  problems.allowConsole(/status of 500/)
  await page.clock.install()
  await open(page, ownServer)
  await expect(await save(page, 'Kept')).toHaveCount(0)
  let failed = 0
  await page.route('**/resources/products/views', (route) => {
    failed++

    return route.fulfill({ status: 500, json: { message: 'No.' } })
  })

  // Past the time an answer is taken as fresh.
  await page.clock.fastForward('01:00')
  await page.evaluate(() => window.dispatchEvent(new Event('visibilitychange')))
  // A server error is tried once more, a second later.
  await expect.poll(async () => (await page.clock.fastForward(2000), failed)).toBeGreaterThan(0)
  await page.waitForLoadState('networkidle')
  await viewsButton(page).click()

  await expect(menu(page).getByRole('menuitemradio', { name: 'Kept' })).toBeVisible()
})
