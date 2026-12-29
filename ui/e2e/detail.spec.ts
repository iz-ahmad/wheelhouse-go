import type { Page, Request } from '@playwright/test'
import { expect, expectAccessible, shot, signIn, test } from './fixtures'

// Product 4 is Jute rug: a draft in the living room, €26.61, with 39 in stock and a long description.
const record = '/admin/api/v1/resources/products/records/4'

const heading = (page: Page, name = 'Jute rug') => page.getByRole('heading', { level: 1, name, exact: true })
const value = (page: Page, label: string) =>
  page
    .locator('dl')
    .filter({ has: page.getByRole('term').getByText(label, { exact: true }) })
    .getByRole('definition')
const button = (page: Page, name: string) => page.getByRole('button', { name, exact: true })
const pencil = (page: Page, column: string) => button(page, `Edit ${column}`)
const pencils = (page: Page) => page.getByRole('main').getByRole('button', { name: /^Edit / })
const input = (page: Page, column: string) => page.getByRole('textbox', { name: column, exact: true })
const link = (page: Page, name: string) => page.getByRole('main').getByRole('link', { name, exact: true })
const crumb = (page: Page, name: string) => page.getByRole('navigation', { name: 'Breadcrumb' }).getByRole('link', { name, exact: true })
const saving = (request: Request) => request.method() === 'PATCH'

async function open(page: Page, server: string | undefined, path = '/products/4') {
  await signIn(page, 'admin', server)
  await page.goto(`${server ?? ''}/admin${path}`)
  await expect(page.getByRole('heading', { level: 1 })).toBeVisible()
}

async function stored(page: Page, server: string): Promise<Record<string, { value: string | null }>> {
  const response = await page.request.get(server + record)
  expect(response.status()).toBe(200)

  return ((await response.json()) as { values: Record<string, { value: string | null }> }).values
}

const at = (page: Page) => new URL(page.url()).pathname

test('a record opens on its detail page', async ({ page }) => {
  await signIn(page, 'admin')
  await page.goto('/admin/products?search=Jute+rug')

  await page.getByRole('link', { name: 'Jute rug', exact: true }).click()

  await expect(heading(page)).toBeFocused()
  expect(at(page)).toBe('/admin/products/4')
  await expect(value(page, 'Price')).toHaveText('€26.61')
  await expect(value(page, 'Category')).toHaveText('Living room')
  await expect(value(page, 'Status')).toHaveText('Draft')
  await expect(value(page, 'Description')).toContainText('Shake it out instead of washing it')
  await expect(link(page, 'Edit')).toBeVisible()
  await expect(button(page, 'Delete')).toBeVisible()
  await expect(pencil(page, 'Price')).toBeVisible()
  await expect(pencil(page, 'Created')).toHaveCount(0)
  await expect(page.getByRole('main').getByRole('textbox')).toHaveCount(0)
  await expectAccessible(page)
  await shot(page, 'detail', 'page')
})

test('a pencil edits money with its currency', async ({ page, ownServer }) => {
  await open(page, ownServer)

  await pencil(page, 'Price').click()
  await expect(input(page, 'Price')).toBeFocused()
  await expect(input(page, 'Price')).toHaveValue('26.61')
  await page.getByRole('combobox', { name: 'Price currency' }).selectOption('USD')
  await input(page, 'Price').fill('30')
  await expectAccessible(page)
  await shot(page, 'detail', 'money')
  await button(page, 'Save').click()

  await expect(value(page, 'Price')).toHaveText('$30.00')
  await expect(pencil(page, 'Price')).toBeVisible()
  expect((await stored(page, ownServer)).price_currency?.value).toBe('USD')
})

test('a pencil edits a relationship', async ({ page, ownServer }) => {
  await open(page, ownServer)

  await pencil(page, 'Category').click()
  await page.getByRole('combobox', { name: /^Category/ }).click()
  await expect(page.getByRole('combobox', { name: 'Search Category' })).toBeFocused()
  await shot(page, 'detail', 'relationship')
  await page.getByRole('option', { name: 'Kitchen' }).click()
  await expect(page.getByRole('combobox', { name: /^Category/ })).toContainText('Kitchen')
  await button(page, 'Save').click()

  await expect(value(page, 'Category')).toHaveText('Kitchen')
  expect((await stored(page, ownServer)).category?.value).toBe('1')
})

test('a pencil edits a long text', async ({ page, ownServer }) => {
  await open(page, ownServer)

  await pencil(page, 'Description').click()
  await expect(input(page, 'Description')).toBeFocused()
  await input(page, 'Description').fill('One line.')
  await input(page, 'Description').press('Enter')
  await input(page, 'Description').pressSequentially('And another.')
  await expect(input(page, 'Description')).toHaveValue('One line.\nAnd another.')
  await input(page, 'Description').press('Control+Enter')

  await expect(value(page, 'Description')).toContainText('And another.')
  await expect(pencil(page, 'Description')).toBeFocused()
  expect((await stored(page, ownServer)).description?.value).toBe('One line.\nAnd another.')
})

test('a refused value stays with the reason', async ({ page, ownServer, problems }) => {
  problems.allowConsole(/status of 422/)
  await open(page, ownServer)

  await pencil(page, 'Stock').click()
  await input(page, 'Stock').fill('-1')
  await input(page, 'Stock').press('Enter')

  await expect(page.getByRole('main').getByRole('alert')).toContainText('at least 0')
  await expect(input(page, 'Stock')).toHaveValue('-1')
  await expectAccessible(page)
  await shot(page, 'detail', 'refused')
  await input(page, 'Stock').press('Escape')
  await expect(input(page, 'Stock')).toHaveCount(0)
  await expect(pencil(page, 'Stock')).toBeFocused()
  await expect(value(page, 'Stock')).toHaveText('39')
  expect((await stored(page, ownServer)).stock?.value).toBe('39')
})

test('one editor at a time, and opening another saves the first', async ({ page, ownServer, problems }) => {
  problems.allowConsole(/status of 422/)
  await open(page, ownServer)
  const sent: Request[] = []
  page.on('request', (request) => saving(request) && sent.push(request))

  await pencil(page, 'Name').click()
  await input(page, 'Name').fill('Jute runner')
  await pencil(page, 'Stock').click()

  await expect(input(page, 'Stock')).toBeFocused()
  await expect(input(page, 'Name')).toHaveCount(0)
  await expect(heading(page, 'Jute runner')).toBeVisible()

  // A refused one stays open, and nothing typed is lost.
  await input(page, 'Stock').fill('-1')
  await pencil(page, 'Name').click()
  await expect(page.getByRole('main').getByRole('alert')).toContainText('at least 0')
  await expect(input(page, 'Stock')).toHaveValue('-1')
  await expect(input(page, 'Name')).toHaveCount(0)

  // An unchanged one just closes.
  await button(page, 'Cancel').click()
  await pencil(page, 'Name').click()
  await pencil(page, 'Stock').click()
  await expect(input(page, 'Stock')).toBeFocused()
  expect(sent).toHaveLength(2)
})

test('a field that isn’t used for this record has no pencil', async ({ page }) => {
  await open(page, undefined)
  await expect(pencil(page, 'Available from')).toBeVisible()

  await page.goto('/admin/products/1')

  await expect(value(page, 'Status')).toHaveText('Live')
  await expect(pencil(page, 'Available from')).toHaveCount(0)
})

test('someone who may only view sees no pencil and no Edit', async ({ page }) => {
  await page.route(`**${record}`, async (route) => {
    const response = await route.fetch()
    await route.fulfill({ response, json: { ...(await response.json()), can_update: false, can_delete: false } })
  })

  await open(page, undefined)

  await expect(value(page, 'Name')).toHaveText('Jute rug')
  await expect(pencils(page)).toHaveCount(0)
  await expect(link(page, 'Edit')).toHaveCount(0)
  await expect(button(page, 'Delete')).toHaveCount(0)
})

test('Edit opens the form, and Back returns', async ({ page }) => {
  await open(page, undefined)

  await link(page, 'Edit').click()

  await expect(page.getByRole('textbox', { name: /^Name/ })).toHaveValue('Jute rug')
  await expect(heading(page)).toBeFocused()
  expect(at(page)).toBe('/admin/products/4/edit')
  await shot(page, 'detail', 'form')
  await page.goBack()
  await expect(value(page, 'Name')).toHaveText('Jute rug')
  expect(at(page)).toBe('/admin/products/4')

  await link(page, 'Edit').click()
  await crumb(page, 'Jute rug').click()
  await expect(value(page, 'Name')).toHaveText('Jute rug')
  expect(at(page)).toBe('/admin/products/4')
})

test('/edit without a detail page leads to the record', async ({ page }) => {
  await open(page, undefined, '/categories')

  await page.goto('/admin/categories/1/edit')

  await expect(page.getByRole('textbox', { name: /^Name/ })).toHaveValue('Kitchen')
  expect(at(page)).toBe('/admin/categories/1')
  await page.goBack()
  await expect(heading(page, 'Categories')).toBeVisible()
})

test('a draft is pointed out', async ({ page, ownServer }) => {
  await open(page, ownServer, '/products/4/edit')
  await page.getByRole('textbox', { name: /^Name/ }).fill('Half done')
  await expect(page.getByText('Draft saved')).toBeVisible()
  await crumb(page, 'Jute rug').click()
  await page.getByRole('alertdialog').getByRole('button', { name: 'Leave' }).click()

  await expect(page.getByRole('main')).toContainText('You have an unsaved draft.')
  await shot(page, 'detail', 'draft')
  await link(page, 'Open the form').click()

  await expect(page.getByRole('region', { name: /^Unsaved changes from/ })).toBeVisible()
  expect(at(page)).toBe('/admin/products/4/edit')
})

test('after creating, the record opens on its detail page', async ({ page, ownServer }) => {
  await open(page, ownServer, '/products/new')
  await page.getByRole('textbox', { name: /^Name/ }).fill('Stool')
  await page.getByRole('combobox', { name: 'Status' }).selectOption('live')

  await button(page, 'Create').click()

  await expect(heading(page, 'Stool')).toBeVisible()
  await expect(value(page, 'Name')).toHaveText('Stool')
  expect(at(page)).toMatch(/^\/admin\/products\/\d+$/)
})

test('an action refreshes the page', async ({ page, ownServer }) => {
  await open(page, ownServer)

  await button(page, 'Actions').click()
  await page.getByRole('menuitem', { name: 'Publish' }).click()

  await expect(value(page, 'Status')).toHaveText('Live')
  await expect(page.getByRole('status').filter({ hasText: 'Publish: done.' })).toBeVisible()
  await expect(pencil(page, 'Available from')).toHaveCount(0)
})

test('an action that leads to a record’s form opens it', async ({ page }) => {
  await page.route(`**${record}/actions/publish`, (route) => route.fulfill({ json: { message: 'Fill in the rest.', to: 'products/4/edit' } }))
  await open(page, undefined)

  await button(page, 'Actions').click()
  await page.getByRole('menuitem', { name: 'Publish' }).click()

  await expect(page.getByRole('textbox', { name: /^Name/ })).toHaveValue('Jute rug')
  expect(at(page)).toBe('/admin/products/4/edit')
})

test('a record that can’t be seen is not found', async ({ page, problems }) => {
  problems.allowConsole(/status of 404/)
  await signIn(page, 'admin')

  await page.goto('/admin/products/99999')

  await expect(heading(page, 'Page not found')).toBeVisible()
})

test('only the keyboard', async ({ page, ownServer }) => {
  await open(page, ownServer)

  await pencil(page, 'Stock').focus()
  await page.keyboard.press('Enter')
  await expect(input(page, 'Stock')).toBeFocused()
  await page.keyboard.type('12')
  await page.keyboard.press('Enter')

  await expect(value(page, 'Stock')).toHaveText('12')
  await expect(pencil(page, 'Stock')).toBeFocused()

  await pencil(page, 'Name').focus()
  await page.keyboard.press('Enter')
  await expect(input(page, 'Name')).toBeFocused()
  await page.keyboard.press('Tab')
  await expect(button(page, 'Save')).toBeFocused()
  await page.keyboard.press('Tab')
  await expect(button(page, 'Cancel')).toBeFocused()
  await page.keyboard.press('Enter')
  await expect(pencil(page, 'Name')).toBeFocused()
})

for (const status of [404, 403]) {
  test(`a record that answers ${status} meanwhile keeps the open editor and what was typed`, async ({ page, ownServer, problems }) => {
    problems.allowConsole(new RegExp(`status of ${status}`))
    await page.clock.install()
    await open(page, ownServer)
    await pencil(page, 'Description').click()
    await input(page, 'Description').fill('Typed and not saved.')
    await page.route(`**${record}`, (route) => route.fulfill({ status, json: { message: 'No longer yours.' } }))

    // The page is read again on coming back to it, once what it has is old.
    await page.clock.fastForward('01:00')
    const read = page.waitForResponse((response) => response.url().endsWith(record) && response.status() === status)
    await page.evaluate(() => window.dispatchEvent(new Event('visibilitychange')))
    await read
    await button(page, 'Save').click()

    await expect(page.getByRole('main').getByRole('alert')).toContainText('No longer yours.')
    await expect(input(page, 'Description')).toHaveValue('Typed and not saved.')
    await button(page, 'Cancel').click()
    await expect(page.getByRole('heading', { level: 1 })).not.toHaveText('Jute rug')
  })
}

test('a long value someone else saved fits the page', async ({ page, ownServer, problems }) => {
  problems.allowConsole(/status of 409/)
  await open(page, ownServer)
  await pencil(page, 'Description').click()
  const theirs = 'Somebody else wrote this. '.repeat(30).trim()
  const changed = await page.request.patch(ownServer + record, {
    headers: { 'Sec-Fetch-Site': 'same-origin' },
    data: { field: 'description', values: { description: theirs }, was: { description: (await stored(page, ownServer)).description?.value } },
  })
  expect(changed.status()).toBe(200)

  await input(page, 'Description').fill('Mine.')
  await input(page, 'Description').press('Control+Enter')

  await expect(button(page, 'Use mine')).toBeVisible()
  await expect(button(page, 'Use theirs')).toBeVisible()
  expect(await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth)).toBe(0)
  await shot(page, 'detail', 'moved')
  await button(page, 'Use theirs').click()
  await expect(value(page, 'Description')).toHaveText(theirs)
})

test('Escape in the currency picker closes only the picker', async ({ page, browserName }) => {
  test.skip(browserName !== 'chromium', 'only Chromium draws the picker in the page, where its keys are seen')
  await open(page, undefined)
  await pencil(page, 'Price').click()
  await input(page, 'Price').fill('1234.56')
  const currency = page.getByRole('combobox', { name: 'Price currency' })

  await currency.press('Space')
  await expect(page.getByRole('option', { name: 'USD' })).toBeVisible()
  await page.keyboard.press('Escape')

  await expect(page.getByRole('option', { name: 'USD' })).toBeHidden()
  await expect(input(page, 'Price')).toHaveValue('1234.56')
  await page.keyboard.press('Escape')
  await expect(input(page, 'Price')).toHaveCount(0)
})

test('the page’s editor says what helps to fill the field', async ({ page }) => {
  // The sample's page edits no time, so its "Created" is made to edit one.
  await page.route('**/resources/products/detail', async (route) => {
    const response = await route.fetch()
    const json = (await response.json()) as { columns: { name: string; edits?: string }[] }
    for (const column of json.columns) if (column.name === 'created_at') column.edits = 'restocked_at'
    await route.fulfill({ response, json })
  })
  await page.route('**/resources/products/form', async (route) => {
    const response = await route.fetch()
    const json = (await response.json()) as { fields: { name: string; help?: string }[] }
    for (const field of json.fields) if (field.name === 'restocked_at') field.help = 'When it last came in.'
    await route.fulfill({ response, json })
  })
  await open(page, undefined)

  await pencil(page, 'Created').click()

  await expect(value(page, 'Created').locator('input')).toHaveAccessibleDescription(/When it last came in\. Times are in .+\./)
})

test('a save refused after leaving the page names the record', async ({ page, ownServer, problems }) => {
  problems.allowConsole(/status of 422/)
  await open(page, ownServer)
  let answer = () => {}
  const held = new Promise<void>((resolve) => (answer = resolve))
  await page.route(`**${record}`, async (route) => {
    if (!saving(route.request())) return route.continue()
    await held
    await route.continue()
  })
  await pencil(page, 'Stock').click()
  await input(page, 'Stock').fill('-1')
  await input(page, 'Stock').press('Enter')
  await crumb(page, 'Products').click()
  await expect(heading(page, 'Products')).toBeVisible()

  answer()

  await expect(page.getByText(/^Stock for Jute rug wasn’t saved: .*at least 0/)).toBeVisible()
})
