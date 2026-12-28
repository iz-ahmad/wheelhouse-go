import type { Page, Request } from '@playwright/test'
import { expect, expectAccessible, shot, signIn, test } from './fixtures'

// Product 4 is Jute rug: a draft, with 39 in stock.
const record = '/admin/api/v1/resources/products/records/4'
const alone = '/products?search=Jute+rug'

const cell = (page: Page, column: string, value: string) =>
  page.getByRole('button', { name: `Edit ${column} for Jute rug, ${value}`, exact: true })
const input = (page: Page, column: string) => page.getByRole('textbox', { name: `${column} for Jute rug`, exact: true })
const choice = (page: Page, column: string) => page.getByRole('combobox', { name: `${column} for Jute rug`, exact: true })
const button = (page: Page, name: string) => page.getByRole('button', { name, exact: true })
const heading = (page: Page) => page.getByRole('heading', { level: 1 })
const row = (page: Page, text: string) => page.getByRole('row').filter({ hasText: text })
const ended = (page: Page) => page.getByRole('dialog', { name: 'Your session ended' })
const saving = (request: Request) => request.method() === 'PATCH'

async function open(page: Page, server: string, path = alone) {
  await signIn(page, 'admin', server)
  await page.goto(`${server}/admin${path}`)
  await expect(heading(page)).toBeVisible()
}

async function values(page: Page, server: string): Promise<Record<string, { value: string | null }>> {
  const response = await page.request.get(server + record)
  expect(response.status()).toBe(200)

  return ((await response.json()) as { values: Record<string, { value: string | null }> }).values
}

const stock = async (page: Page, server: string) => (await values(page, server)).stock?.value

/** Chooses as a person would, from the open list where the browser draws one. */
async function choose(page: Page, column: string, label: string, value: string) {
  const option = page.getByRole('option', { name: label, exact: true })
  // A browser that draws the list opens it just after the select appears.
  const opened = await option.waitFor({ timeout: 2000 }).then(
    () => true,
    () => false,
  )
  await (opened ? option.click() : choice(page, column).selectOption(value))
}

/** The values that were sent, one for each save. */
function sent(page: Page): unknown[] {
  const bodies: unknown[] = []
  page.on('request', (request) => {
    if (saving(request)) bodies.push(request.postDataJSON())
  })

  return bodies
}

async function change(page: Page, from: string, to: string) {
  await cell(page, 'Stock', from).click()
  await expect(input(page, 'Stock')).toHaveValue(from)
  await input(page, 'Stock').fill(to)
  await input(page, 'Stock').press('Enter')
}

async function supplier(page: Page, server: string) {
  await open(page, server, '/suppliers/new')
  await page.getByRole('textbox', { name: /^Name/ }).fill('Oakworks')
  await page.getByRole('textbox', { name: /^Contact email/ }).fill('hello@example.com')
  await page.getByRole('textbox', { name: /^Country/ }).fill('SE')
  await page.getByRole('switch', { name: 'Active' }).check()
  await button(page, 'Create').click()
  await expect(page.getByRole('status').filter({ hasText: 'Supplier created.' })).toBeVisible()
  await page.goto(`${server}/admin/suppliers`)
}

const active = (page: Page) => page.getByRole('switch', { name: 'Active for Oakworks' })

test('a switch in a row saves at once', async ({ page, ownServer }) => {
  await supplier(page, ownServer)
  await expect(active(page)).toBeChecked()
  const bodies = sent(page)

  const answered = page.waitForResponse((response) => saving(response.request()))
  await active(page).click()

  await expect(active(page)).not.toBeChecked()
  expect((await answered).status()).toBe(200)
  expect(bodies).toEqual([{ field: 'active', values: { active: 'false' }, was: { active: 'true' } }])
  expect(new URL(page.url()).pathname).toBe('/admin/suppliers')
  await shot(page, 'edit', 'switch')
  await page.reload()
  await expect(active(page)).not.toBeChecked()
})

test('a refused switch goes back and says why', async ({ page, ownServer, problems }) => {
  problems.allowConsole(/status of 403/)
  await supplier(page, ownServer)
  await page.route('**/resources/suppliers/records/*', (route) =>
    saving(route.request()) ? route.fulfill({ status: 403, json: { message: 'This action is unauthorized.' } }) : route.continue(),
  )

  await active(page).click()

  await expect(page.getByText('Active for Oakworks: This action is unauthorized.')).toBeVisible()
  await expect(active(page)).toBeChecked()
})

test('Enter saves and Escape cancels', async ({ page, ownServer }) => {
  await open(page, ownServer)

  await cell(page, 'Stock', '39').click()
  await expect(input(page, 'Stock')).toBeFocused()
  await shot(page, 'edit', 'number')
  await input(page, 'Stock').fill('12')
  await input(page, 'Stock').press('Enter')

  await expect(cell(page, 'Stock', '12')).toBeFocused()
  expect(await stock(page, ownServer)).toBe('12')

  await cell(page, 'Stock', '12').click()
  await input(page, 'Stock').fill('5')
  await input(page, 'Stock').press('Escape')

  await expect(cell(page, 'Stock', '12')).toBeFocused()
  await expect(input(page, 'Stock')).toHaveCount(0)
  expect(await stock(page, ownServer)).toBe('12')
})

test('leaving a changed cell saves it', async ({ page, ownServer }) => {
  await open(page, ownServer)
  const bodies = sent(page)

  await cell(page, 'Stock', '39').click()
  await input(page, 'Stock').fill('7')
  await heading(page).click()

  await expect(cell(page, 'Stock', '7')).toBeVisible()
  expect(await stock(page, ownServer)).toBe('7')

  // Left as it was, it closes and nothing is sent.
  await cell(page, 'Stock', '7').click()
  await expect(input(page, 'Stock')).toHaveValue('7')
  await heading(page).click()
  await expect(input(page, 'Stock')).toHaveCount(0)
  expect(bodies).toHaveLength(1)
})

test('a wrong value stays in the cell with the reason', async ({ page, ownServer, problems }) => {
  problems.allowConsole(/status of 422/)
  await open(page, ownServer)
  const bodies = sent(page)

  await change(page, '39', '-1')

  await expect(page.getByRole('alert')).toContainText('at least 0')
  await expect(input(page, 'Stock')).toHaveValue('-1')
  await expect(input(page, 'Stock')).toHaveAttribute('aria-invalid', 'true')
  await expectAccessible(page)
  await shot(page, 'edit', 'error')
  // Leaving doesn't send again what was refused.
  await heading(page).click()
  await expect(input(page, 'Stock')).toHaveValue('-1')
  expect(bodies).toHaveLength(1)
  expect(await stock(page, ownServer)).toBe('39')

  await input(page, 'Stock').press('Escape')
  await expect(cell(page, 'Stock', '39')).toBeFocused()
})

test('a value changed by someone else is not overwritten', async ({ page, ownServer, browser, problems }) => {
  problems.allowConsole(/status of 409/)
  const context = await browser.newContext()
  const other = await context.newPage()
  await open(page, ownServer)
  await open(other, ownServer)
  const theyChange = async (from: string, to: string) => {
    await other.reload()
    await change(other, from, to)
    await expect(cell(other, 'Stock', to)).toBeVisible()
  }

  await cell(page, 'Stock', '39').click()
  await expect(input(page, 'Stock')).toHaveValue('39')
  await theyChange('39', '50')
  await input(page, 'Stock').fill('60')
  await input(page, 'Stock').press('Enter')

  await expect(page.getByRole('alert')).toContainText('This is now 50. Someone changed it.')
  expect(await stock(page, ownServer)).toBe('50')
  await expectAccessible(page)
  await shot(page, 'edit', 'conflict')
  await button(page, 'Keep 50').click()
  await expect(cell(page, 'Stock', '50')).toBeFocused()

  await cell(page, 'Stock', '50').click()
  await expect(input(page, 'Stock')).toHaveValue('50')
  await theyChange('50', '51')
  await input(page, 'Stock').fill('60')
  await input(page, 'Stock').press('Enter')
  await button(page, 'Use mine').click()

  await expect(cell(page, 'Stock', '60')).toBeFocused()
  expect(await stock(page, ownServer)).toBe('60')
  await context.close()
})

test('a row that no longer matches leaves, and the list says so', async ({ page, ownServer }) => {
  await open(page, ownServer, '/products?tab=drafts')

  await cell(page, 'Status', 'Draft').click()
  // The select or, with its list open, the option chosen now.
  await expect(page.locator('select:focus, select :focus')).toHaveCount(1)
  await shot(page, 'edit', 'select')
  await choose(page, 'Status', 'Live', 'live')

  await expect(page.getByText('“Jute rug” is saved and no longer in this list.')).toBeVisible()
  await expect(row(page, 'Jute rug')).toHaveCount(0)
  await expect(page.getByRole('region', { name: 'Products' })).toBeFocused()
  expect((await values(page, ownServer)).status?.value).toBe('live')
})

test('a change that needs another field leads to the form', async ({ page, ownServer, problems }) => {
  problems.allowConsole(/status of 422/)
  await open(page, ownServer)
  const message = 'The available from field is required.'
  await page.route('**' + record, (route) =>
    saving(route.request())
      ? route.fulfill({ status: 422, json: { message, errors: { available_on: [message] } } })
      : route.continue(),
  )

  await cell(page, 'Status', 'Draft').click()
  await choose(page, 'Status', 'Live', 'live')

  await expect(page.getByRole('alert')).toContainText(message)
  await page.getByRole('link', { name: 'Open the form' }).click()
  await expect(page).toHaveURL(/\/admin\/products\/4\/edit$/)
})

test('a record that may not be changed offers no way to edit', async ({ page, ownServer }) => {
  await supplier(page, ownServer)
  const locked = async (path: string) =>
    page.route(path, async (route) => {
      const response = await route.fetch()
      await route.fulfill({ response, json: { ...(await response.json()), can_update: false } })
    })
  await locked('**/resources/suppliers/records/1')
  await locked('**' + record)

  await active(page).hover()
  await expect(active(page)).toBeDisabled()

  await page.goto(`${ownServer}/admin${alone}`)
  await cell(page, 'Stock', '39').focus()

  await expect(cell(page, 'Stock', '39')).toBeDisabled()
  await expect(cell(page, 'Stock', '39')).toBeFocused()
  await page.keyboard.press('Enter')
  await expect(input(page, 'Stock')).toHaveCount(0)
  await page.mouse.move(0, 0)
  await cell(page, 'Stock', '39').hover()
  await expect(page.locator('[data-tooltip]')).toHaveText("You can't change this record")
  await shot(page, 'edit', 'read_only')
})

test('a lost connection keeps what was typed', async ({ page, ownServer, problems }) => {
  problems.allowConsole(/ERR_|Failed to load resource|NetworkError|access control|Could not connect/)
  await open(page, ownServer)
  let offline = true
  await page.route('**' + record, (route) =>
    saving(route.request()) && offline ? route.abort('connectionrefused') : route.continue(),
  )

  await change(page, '39', '12')

  await expect(page.getByRole('alert')).toBeVisible()
  await expect(input(page, 'Stock')).toHaveValue('12')
  offline = false
  await input(page, 'Stock').press('Enter')
  await expect(cell(page, 'Stock', '12')).toBeVisible()
  expect(await stock(page, ownServer)).toBe('12')
})

test('a link followed right after a change asks nothing', async ({ page, ownServer }) => {
  await open(page, ownServer)
  await cell(page, 'Stock', '39').click()
  await input(page, 'Stock').fill('12')

  await page.getByRole('link', { name: 'Jute rug', exact: true }).click()

  await expect(page).toHaveURL(/\/admin\/products\/4$/)
  await expect(page.getByRole('alertdialog')).toHaveCount(0)
  await expect.poll(() => stock(page, ownServer)).toBe('12')
})

test('a link followed with a refused value asks first', async ({ page, ownServer, problems }) => {
  problems.allowConsole(/status of 422/)
  await open(page, ownServer)
  await change(page, '39', '-1')
  await expect(page.getByRole('alert')).toContainText('at least 0')

  await page.getByRole('link', { name: 'Jute rug', exact: true }).click()

  await expect(page.getByRole('alertdialog')).toContainText('Leave without saving?')
  await page.getByRole('alertdialog').getByRole('button', { name: 'Stay' }).click()
  await expect(input(page, 'Stock')).toHaveValue('-1')
})

test('a session that ends during an edit loses nothing', async ({ page, ownServer, context, problems }) => {
  problems.allowConsole(/status of 40[13]/)
  await open(page, ownServer)
  await cell(page, 'Stock', '39').click()
  await input(page, 'Stock').fill('12')
  await context.clearCookies()

  await input(page, 'Stock').press('Enter')

  await expect(ended(page)).toBeVisible()
  await signIn(page, 'admin', ownServer)
  await ended(page).getByRole('button', { name: 'Continue' }).click()
  await expect(ended(page)).toHaveCount(0)
  await expect(input(page, 'Stock')).toHaveValue('12')
  await input(page, 'Stock').press('Enter')
  await expect(cell(page, 'Stock', '12')).toBeVisible()
  expect(await stock(page, ownServer)).toBe('12')
})

test('only the keyboard', async ({ page, ownServer }) => {
  await open(page, ownServer)
  await cell(page, 'Stock', '39').focus()
  await shot(page, 'edit', 'pencil')

  await page.keyboard.press('Enter')
  await expect(input(page, 'Stock')).toBeFocused()
  await page.keyboard.press('ControlOrMeta+a')
  await page.keyboard.type('8')
  await page.keyboard.press('Tab')

  // On to the next control of the row, and saved behind it.
  await expect(cell(page, 'Stock', '8')).toBeVisible()
  await expect(cell(page, 'Stock', '8')).not.toBeFocused()
  await expect(row(page, 'Jute rug').locator(':focus')).toHaveCount(1)
  expect(await stock(page, ownServer)).toBe('8')

  await page.keyboard.press('Shift+Tab')
  await expect(cell(page, 'Stock', '8')).toBeFocused()
  await page.keyboard.press('Enter')
  await page.keyboard.press('Escape')
  await expect(cell(page, 'Stock', '8')).toBeFocused()
})

test('a click in an editor doesn’t open the record', async ({ page, ownServer }) => {
  await open(page, ownServer)

  await cell(page, 'Stock', '39').click()
  await input(page, 'Stock').click()

  await expect(input(page, 'Stock')).toBeFocused()
  expect(new URL(page.url()).pathname).toBe('/admin/products')
  await expect(page.getByRole('checkbox', { name: 'Select Jute rug' })).not.toBeChecked()
})

/** Holds each save until let go, and answers it as said. */
async function answerLater(page: Page, status: number, body: object) {
  let go = () => {}
  const released = new Promise<void>((resolve) => (go = resolve))
  await page.route('**' + record, async (route) => {
    if (!saving(route.request())) return route.continue()
    await released
    await route.fulfill({ status, json: body })
  })

  return () => go()
}

test('a save refused after moving on is still said', async ({ page, ownServer, problems }) => {
  problems.allowConsole(/status of 422/)
  await open(page, ownServer)
  const answer = await answerLater(page, 422, { message: 'Too low.', errors: { stock: ['Too low.'] } })
  await cell(page, 'Stock', '39').click()
  await input(page, 'Stock').fill('1')
  await page.getByRole('link', { name: 'Jute rug', exact: true }).click()
  await expect(page).toHaveURL(/\/admin\/products\/4$/)

  answer()

  await expect(page.getByText('Stock for Jute rug wasn’t saved: Too low.')).toBeVisible()
  await shot(page, 'edit', 'not_saved')
})

test('a save whose answer is lost shows what the server has', async ({ page, ownServer, problems }) => {
  problems.allowConsole(/ERR_|Failed to load resource|NetworkError|access control|Could not connect/)
  await supplier(page, ownServer)
  // The server saves, and its answer doesn't arrive.
  await page.route('**/resources/suppliers/records/1', async (route) => {
    if (!saving(route.request())) return route.continue()
    await route.fetch()
    await route.abort('connectionreset')
  })

  await active(page).click()

  await expect(page.getByText(/^Active for Oakworks: /)).toBeVisible()
  await expect(active(page)).not.toBeChecked()
})

test('a field this record doesn’t use offers no editing', async ({ page, ownServer }) => {
  await open(page, ownServer)
  // Stock is shown for live products only, and Jute rug is a draft.
  await page.route('**/resources/products/form', async (route) => {
    const response = await route.fetch()
    const form = await response.json()
    const fields = form.fields.map((field: { name: string }) =>
      field.name === 'stock' ? { ...field, visible_when: { op: 'eq', field: 'status', values: ['live'] } } : field,
    )
    await route.fulfill({ response, json: { ...form, fields } })
  })

  await cell(page, 'Stock', '39').click()

  await expect(cell(page, 'Stock', '39')).toBeDisabled()
  await expect(page.getByText('This field isn’t used for this record.')).toBeVisible()
  await shot(page, 'edit', 'unused_field')
  await expect(input(page, 'Stock')).toHaveCount(0)
})

test('a tap on a record that may not be changed says so', async ({ page, ownServer }) => {
  await open(page, ownServer)
  await page.route('**' + record, async (route) => {
    const response = await route.fetch()
    await route.fulfill({ response, json: { ...(await response.json()), can_update: false } })
  })

  // No pointing first, as a finger does it.
  await cell(page, 'Stock', '39').dispatchEvent('click')

  await expect(page.getByRole('status').getByText("You can't change this record")).toBeVisible()
  await expect(input(page, 'Stock')).toHaveCount(0)
})

test('a toggle that can be left unset is chosen from three', async ({ page, ownServer }) => {
  await supplier(page, ownServer)
  await page.route('**/api/v1/resources/suppliers', async (route) => {
    const response = await route.fetch()
    const resource = await response.json()
    const columns = resource.columns.map((column: { name: string }) => (column.name === 'active' ? { ...column, blank: true } : column))
    await route.fulfill({ response, json: { ...resource, columns } })
  })
  await page.route('**/resources/suppliers/form', async (route) => {
    const response = await route.fetch()
    const form = await response.json()
    const fields = form.fields.map((field: { name: string }) => (field.name === 'active' ? { ...field, blank: true } : field))
    await route.fulfill({ response, json: { ...form, fields } })
  })
  await page.reload()

  await page.getByRole('button', { name: 'Edit Active for Oakworks, Yes' }).click()

  const select = page.getByRole('combobox', { name: 'Active for Oakworks' })
  await expect(select.locator('option')).toHaveText(['Not set', 'Yes', 'No'])
  await shot(page, 'edit', 'unset_toggle')
  await expect(active(page)).toHaveCount(0)
  await select.selectOption('false')

  await expect(page.getByRole('button', { name: 'Edit Active for Oakworks, No' })).toBeFocused()
})

test('a switch that needs another field leads to the form', async ({ page, ownServer, problems }) => {
  problems.allowConsole(/status of 422/)
  await supplier(page, ownServer)
  const message = 'The country field is required.'
  await page.route('**/resources/suppliers/records/1', (route) =>
    saving(route.request()) ? route.fulfill({ status: 422, json: { message, errors: { country: [message] } } }) : route.continue(),
  )

  await active(page).click()
  await expect(page.getByRole('link', { name: 'Open the form' })).toBeVisible()
  await shot(page, 'edit', 'switch_form')
  await page.getByRole('link', { name: 'Open the form' }).click()

  await expect(page).toHaveURL(/\/admin\/suppliers\/1$/)
})

test('Escape before the editor is there leaves the cell as it was', async ({ page, ownServer }) => {
  await open(page, ownServer)
  let release = () => {}
  const held = new Promise<void>((resolve) => (release = resolve))
  await page.route('**' + record, async (route) => {
    await held
    await route.continue()
  })
  await cell(page, 'Stock', '39').focus()
  await page.keyboard.press('Enter')

  await page.keyboard.press('Escape')
  const answered = page.waitForResponse((response) => response.url().endsWith(record))
  release()
  await answered

  await expect(cell(page, 'Stock', '39')).not.toHaveAttribute('aria-busy')
  await expect(cell(page, 'Stock', '39')).toBeFocused()
  await expect(input(page, 'Stock')).toHaveCount(0)
})

test('pencils make a list no wider where a pointer can hover', async ({ page, ownServer, isMobile }) => {
  test.skip(isMobile, 'a finger needs the pencil drawn in a place of its own')
  // Narrow enough that every column is as tight as it gets.
  await page.setViewportSize({ width: 900, height: 800 })
  await open(page, ownServer, '/products')
  const width = () => page.getByRole('table').evaluate((table) => table.scrollWidth)
  await expect(cell(page, 'Stock', '39')).toBeVisible()
  const editable = await width()
  await page.route('**/api/v1/resources/products', async (route) => {
    const response = await route.fetch()
    const resource = await response.json()
    const columns = resource.columns.map((column: { edits: string }) => ({ ...column, edits: '' }))
    await route.fulfill({ response, json: { ...resource, columns } })
  })

  await page.reload()

  await expect(page.getByRole('link', { name: 'Jute rug', exact: true })).toBeVisible()
  await expect(page.getByRole('button', { name: /^Edit / })).toHaveCount(0)
  expect(await width()).toBe(editable)
})

test('an editor in the last column of a phone stays inside the scroll area', async ({ page, ownServer }) => {
  await page.setViewportSize({ width: 360, height: 720 })
  await open(page, ownServer)

  for (const dir of ['ltr', 'rtl']) {
    await page.evaluate((to) => (document.documentElement.dir = to), dir)
    await cell(page, 'Stock', '39').click()
    await expect(input(page, 'Stock')).toBeFocused()
    const [area, box] = await Promise.all([page.getByRole('region', { name: 'Products' }).boundingBox(), input(page, 'Stock').boundingBox()])
    expect(box!.x, dir).toBeGreaterThanOrEqual(area!.x)
    expect(box!.x + box!.width, dir).toBeLessThanOrEqual(area!.x + area!.width)
    await input(page, 'Stock').press('Escape')
  }
})

test('an editable title is still the way to its record', async ({ page, ownServer }) => {
  await open(page, ownServer)

  await cell(page, 'Name', 'Jute rug').click()
  await expect(input(page, 'Name')).toHaveValue('Jute rug')
  await shot(page, 'edit', 'text')
  await input(page, 'Name').press('Escape')
  await page.getByRole('link', { name: 'Jute rug', exact: true }).click()

  await expect(page).toHaveURL(/\/admin\/products\/4$/)
})

test('an open editor is accessible in both themes', async ({ page, ownServer }) => {
  await open(page, ownServer)
  await cell(page, 'Status', 'Draft').click()
  await expect(choice(page, 'Status')).toBeVisible()

  await expectAccessible(page)
  await page.emulateMedia({ colorScheme: 'dark' })
  await expectAccessible(page)
})
