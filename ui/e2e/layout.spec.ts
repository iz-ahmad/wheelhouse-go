import type { Page } from '@playwright/test'
import { expect, signIn, test } from './fixtures'

interface State {
  name: string
  path: string
  who?: 'admin' | 'support' | 'member' | 'guest'
  widths?: number[]
  reach?: (page: Page) => Promise<void>
}

const narrow = [360, 768]
const name = (page: Page) => page.getByRole('textbox', { name: /^Name/ })
const button = (page: Page, label: string) => page.getByRole('button', { name: label, exact: true })
const shows = (page: Page, text: string | RegExp) => expect(page.getByText(text).first()).toBeVisible()

const answerSaves = (page: Page, status: number, body: (record: unknown) => unknown) =>
  page.route('**/resources/products/records/1', async (route) => {
    if (route.request().method() !== 'PUT' || route.request().headers()['precognition']) {
      return route.continue()
    }
    const current = await (await page.request.get(route.request().url())).json()

    return route.fulfill({ status, json: body(current) })
  })

const states: State[] = [
  { name: 'home', path: '' },
  { name: 'list', path: '/products' },
  { name: 'empty list', path: '/suppliers' },
  { name: 'search without a match', path: '/products?search=zzzz' },
  { name: 'filtered list', path: '/products?tab=live&filter=status:live&filter=category:1&filter=stock:1..&filter=created_at:2000-01-01..' },
  { name: 'filters without a match', path: '/products?filter=price:..1' },
  {
    name: 'open filters',
    path: '/products?filter=status:live',
    reach: async (page) => {
      await page.getByRole('button', { name: /^Filters/ }).click()
      await expect(page.getByRole('dialog', { name: 'Filters' })).toBeVisible()
    },
  },
  {
    name: 'totals that failed',
    path: '/products',
    reach: async (page) => {
      await page.route('**/resources/products/totals*', (route) => route.fulfill({ status: 500, json: { message: 'Server Error' } }))
      await page.reload()
      await shows(page, 'Totals couldn’t be loaded.')
    },
  },
  {
    name: 'open views',
    path: '/products',
    reach: async (page) => {
      await page.locator('button[data-views]').click()
      await expect(page.getByRole('menu')).toBeVisible()
    },
  },
  {
    name: 'name a view',
    path: '/products',
    reach: async (page) => {
      await page.locator('button[data-views]').click()
      await page.getByRole('menuitem', { name: 'Save this view…' }).click()
      await expect(page.getByRole('dialog', { name: 'Save this view' })).toBeVisible()
    },
  },
  {
    name: 'open columns',
    path: '/customers',
    reach: async (page) => {
      await button(page, 'Columns').click()
      await page.getByRole('checkbox', { name: 'Added' }).check()
      // Nothing here may stay chosen for the next test.
      await button(page, 'Reset').click()
      await expect(page.getByRole('dialog', { name: 'Columns' })).toBeVisible()
    },
  },
  {
    name: 'open palette',
    path: '/products',
    reach: async (page) => {
      await page.getByRole('banner').getByRole('button', { name: 'Search' }).click()
      await page.getByRole('combobox', { name: 'Search' }).fill('a')
      await expect(page.getByRole('option', { name: 'See all in Products' })).toBeVisible()
    },
  },
  {
    name: 'open editor',
    path: '/products?search=Jute+rug',
    reach: async (page) => {
      await page.getByRole('button', { name: /^Edit Stock for / }).click()
      await expect(page.getByRole('textbox', { name: 'Stock for Jute rug' })).toBeFocused()
    },
  },
  { name: 'open drawer', path: '/products', widths: narrow, reach: (page) => button(page, 'Open menu').click() },
  { name: 'open user menu', path: '/products', reach: (page) => page.getByRole('button', { name: /Ada Admin|AA/ }).click() },
  { name: 'create', path: '/products/new' },
  {
    name: 'create with errors',
    path: '/products/new',
    reach: async (page) => {
      await button(page, 'Create').click()
      await shows(page, 'Check the form')
    },
  },
  { name: 'record with a long name', path: '/products/17/edit' },
  { name: 'detail page', path: '/products/4' },
  { name: 'detail page with a long name', path: '/products/17' },
  {
    name: 'detail editor',
    path: '/products/4',
    reach: async (page) => {
      await button(page, 'Edit Price').click()
      await expect(page.getByRole('textbox', { name: 'Price', exact: true })).toBeFocused()
    },
  },
  { name: 'second tab', path: '/products/1/edit', reach: (page) => page.getByRole('tab', { name: 'Stock' }).click() },
  { name: 'open picker', path: '/products/1/edit', reach: (page) => page.getByRole('combobox', { name: /^Category/ }).click() },
  {
    name: 'open row menu',
    path: '/products',
    reach: async (page) => {
      await button(page, 'Actions for Jute rug').click()
      await expect(page.getByRole('menuitem', { name: 'Publish' })).toBeVisible()
    },
  },
  {
    name: 'action question',
    path: '/products/4/edit',
    reach: async (page) => {
      await button(page, 'Actions').click()
      await page.getByRole('menuitem', { name: 'Archive' }).click()
      await expect(page.getByRole('alertdialog')).toBeVisible()
    },
  },
  {
    name: 'action form',
    path: '/products/4/edit',
    reach: async (page) => {
      await button(page, 'Actions').click()
      await page.getByRole('menuitem', { name: 'Move to category' }).click()
      await expect(page.getByRole('alertdialog').getByRole('combobox', { name: /^Category/ })).toBeVisible()
    },
  },
  {
    name: 'selection bar',
    path: '/products',
    reach: async (page) => {
      await page.getByRole('checkbox', { name: 'Select Jute rug' }).check()
      await expect(page.getByRole('region', { name: 'Selection' })).toBeVisible()
    },
  },
  {
    name: 'selection’s question',
    path: '/products',
    reach: async (page) => {
      await page.getByRole('checkbox', { name: 'Select Jute rug' }).check()
      await page.getByRole('region', { name: 'Selection' }).getByRole('button', { name: 'Actions' }).click()
      await page.getByRole('menuitem', { name: 'Move to category' }).click()
      await expect(page.getByRole('alertdialog').getByRole('combobox', { name: /^Category/ })).toBeVisible()
    },
  },
  {
    // Refused, so nothing changes.
    name: 'selection’s report',
    path: '/categories',
    reach: async (page) => {
      await page.getByRole('checkbox', { name: 'Select Kitchen' }).check()
      await button(page, 'Delete').click()
      await page.getByRole('alertdialog').getByRole('button', { name: 'Delete' }).click()
      await expect(page.getByRole('alertdialog')).toContainText('1 refused')
    },
  },
  { name: 'read-only', path: '/users/1', who: 'support' },
  { name: 'can’t create', path: '/users/new' },
  { name: 'refused', path: '/products', who: 'member' },
  { name: 'sign-in', path: '/login', who: 'guest' },
  {
    name: 'sign-in with an error',
    path: '/login',
    who: 'guest',
    reach: async (page) => {
      // Attempts are counted by login, and the browsers share this server.
      await page.getByLabel('Email').fill(`${test.info().project.name}-with-a-long-address@example.com`)
      await page.getByLabel('Password').fill('not-the-one')
      await button(page, 'Sign in').click()
      await expect(page.getByRole('alert')).toBeVisible()
    },
  },
  { name: 'not found', path: '/nothing/1' },
  {
    name: 'delete dialog',
    path: '/products/17/edit',
    reach: async (page) => {
      await button(page, 'Delete').click()
      await expect(page.getByRole('alertdialog')).toBeVisible()
    },
  },
  {
    name: 'leave dialog',
    path: '/products/1/edit',
    reach: async (page) => {
      await name(page).fill('Changed')
      await page.getByRole('navigation', { name: 'Breadcrumb' }).getByRole('link', { name: 'Products' }).click()
      await expect(page.getByRole('alertdialog')).toBeVisible()
    },
  },
  {
    name: 'conflict dialog',
    path: '/products/1/edit',
    reach: async (page) => {
      await answerSaves(page, 409, (current) => {
        const record = current as { values: Record<string, { value: string }> }
        record.values.name!.value = 'A much longer name that somebody else gave this product while it was open here'

        return { message: 'Changed.', current: record }
      })
      await name(page).fill('Mine')
      await button(page, 'Save').click()
      await expect(page.getByRole('alertdialog')).toBeVisible()
    },
  },
  {
    name: 'lost session',
    path: '/products/1/edit',
    reach: async (page) => {
      await answerSaves(page, 401, () => ({ message: 'Unauthenticated.' }))
      await name(page).fill('Changed')
      await button(page, 'Save').click()
      await expect(page.getByRole('dialog', { name: 'Your session ended' })).toBeVisible()
    },
  },
  {
    name: 'draft offer',
    path: '/products/1/edit',
    reach: async (page) => {
      await name(page).fill('Half done')
      await shows(page, 'Draft saved')
      page.once('dialog', (dialog) => void dialog.accept())
      await page.reload()
      await shows(page, /^Unsaved changes from/)
    },
  },
]

// What sticks out of the window, leaving aside what scrolls inside its own box.
const outside = (page: Page) =>
  page.evaluate(() => {
    const width = document.documentElement.clientWidth
    const scrolls = (element: Element) => {
      for (let up = element.parentElement; up; up = up.parentElement) {
        if (['auto', 'scroll'].includes(getComputedStyle(up).overflowX) && up.scrollWidth > up.clientWidth) {
          return true
        }
      }

      return false
    }

    return [...document.querySelectorAll('a, button, input, select, textarea, h1, h2, h3, p, dt, dd')]
      .filter((element) => {
        const box = element.getBoundingClientRect()

        return element.checkVisibility() && box.width > 0 && (box.left < -1 || box.right > width + 1) && !scrolls(element)
      })
      .map((element) => element.outerHTML.slice(0, 100))
  })

const sideways = (page: Page) => page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth)

async function fits(page: Page, widths: number[]) {
  for (const width of widths) {
    await page.setViewportSize({ width, height: 720 })
    for (const dir of ['ltr', 'rtl']) {
      await page.evaluate((to) => (document.documentElement.dir = to), dir)
      await expect.poll(() => outside(page), { message: `outside at ${width} ${dir}` }).toEqual([])
      expect(await sideways(page), `sideways at ${width} ${dir}`).toBeLessThanOrEqual(0)
    }
  }
}

for (const state of states) {
  test(`${state.name} fits the window`, async ({ page, problems }) => {
    problems.allowConsole(/status of (401|403|404|409|422|500)/)
    const widths = state.widths ?? [360, 768, 1280]
    await page.setViewportSize({ width: widths[0]!, height: 720 })
    if (state.who !== 'guest') {
      await signIn(page, state.who ?? 'admin')
    }
    await page.goto(`/admin${state.path}`)
    await expect(page.getByRole('heading').first()).toBeVisible()
    await state.reach?.(page)

    await fits(page, widths)
  })
}

// A record in the trash takes a server of its own.
test('the trash and a record in it fit the window', async ({ page, ownServer }) => {
  await page.setViewportSize({ width: 360, height: 720 })
  await signIn(page, 'admin', ownServer)
  for (const key of [4, 17]) {
    const deleted = await page.request.delete(`${ownServer}/admin/api/v1/resources/products/records/${key}`, {
      headers: { 'Sec-Fetch-Site': 'same-origin' },
    })
    expect(deleted.status()).toBe(204)
  }
  for (const path of ['/products?tab=trash', '/products/trash/4', '/products/trash/17']) {
    await page.goto(`${ownServer}/admin${path}`)
    await expect(page.getByRole('heading').first()).toBeVisible()
    await fits(page, [360, 768, 1280])
  }
})
