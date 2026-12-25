import type { Page } from '@playwright/test'
import { expect, signIn, test } from './fixtures'

const mobile = (page: Page) => (page.viewportSize()?.width ?? 1280) < 1024
const user = (page: Page) => page.getByRole('button', { name: /Ada Admin/ })
const menu = (page: Page) => page.getByRole('menu')

// What moves, by its role or tag. wh-wait only holds back a loading state.
async function watch(page: Page) {
  await page.addInitScript(() => {
    const moves: string[] = []
    Object.assign(window, { moves })
    for (const type of ['transitionrun', 'animationstart'] as const) {
      document.addEventListener(
        type,
        (event) => {
          const target = event.target as Element
          const what = 'animationName' in event ? event.animationName : event.propertyName
          if (what !== 'wh-wait') moves.push(`${target.closest('[role]')?.role ?? target.tagName} ${what}`)
        },
        true,
      )
    }
  })
}
const moves = (page: Page) => page.evaluate(() => (window as unknown as { moves: string[] }).moves)

test('popups move in and out', async ({ page }) => {
  await watch(page)
  await signIn(page, 'admin')
  await page.goto('/admin/products')
  // The first opening may still be waiting for the menu's script.
  await user(page).click()
  await expect(menu(page)).toBeVisible()
  await page.keyboard.press('Escape')
  await expect(menu(page)).toHaveCount(0)
  const faded = async () => (await moves(page)).filter((move) => move === 'menu opacity').length
  const before = await faded()

  await user(page).click()

  await expect(menu(page)).toBeVisible()
  await expect.poll(faded).toBeGreaterThan(before)
})

test('nothing moves for someone who asked for less motion', async ({ page, ownServer }) => {
  await page.emulateMedia({ reducedMotion: 'reduce' })
  await watch(page)
  await signIn(page, 'admin', ownServer)
  await page.goto(`${ownServer}/admin/products/1`)
  const name = page.getByRole('textbox', { name: /^Name/ })
  await expect(name).toBeVisible()

  await user(page).click()
  await expect(menu(page)).toBeVisible()
  await page.keyboard.press('Escape')
  await expect(menu(page)).toHaveCount(0)

  if (mobile(page)) {
    await page.getByRole('button', { name: 'Open menu' }).click()
    await page.getByRole('button', { name: 'Close menu' }).click()
    await expect(page.getByRole('dialog')).toHaveCount(0)
  }

  await page.getByRole('combobox', { name: /^Category/ }).click()
  await expect(page.getByRole('option', { name: 'Kitchen' })).toBeVisible()
  await page.keyboard.press('Escape')
  await expect(page.getByRole('option', { name: 'Kitchen' })).toHaveCount(0)

  await page.getByRole('tab', { name: 'Stock' }).click()
  await expect(page.getByRole('textbox', { name: 'Stock', exact: true })).toBeVisible()
  await page.getByRole('tab', { name: 'Details' }).click()
  await name.fill('Quiet skillet')
  await page.getByRole('button', { name: 'Save', exact: true }).click()
  await expect(page.getByText('Changes saved.')).toBeVisible()

  await page.getByRole('button', { name: 'Delete' }).click()
  await expect(page.getByRole('alertdialog')).toBeVisible()
  await page.getByRole('button', { name: 'Cancel' }).click()
  await expect(page.getByRole('alertdialog')).toHaveCount(0)

  expect(await moves(page)).toEqual([])
})

test('a menu closed while it opens goes away', async ({ page }) => {
  await signIn(page, 'admin')
  await page.goto('/admin/products')
  await user(page).click()
  await page.keyboard.press('Escape')
  await expect(menu(page)).toHaveCount(0)

  for (let turn = 0; turn < 5; turn++) {
    await user(page).press('Enter')
    await page.keyboard.press('Escape')
  }

  await expect(menu(page)).toHaveCount(0)
  await expect(user(page)).toBeFocused()
})

test('icons stay in place while the sidebar folds', async ({ page }) => {
  test.skip(mobile(page), 'small screens have a drawer')
  await signIn(page, 'admin')
  await page.goto('/admin/products')
  const icon = page.getByRole('navigation', { name: 'Resources' }).getByRole('link', { name: /Products/ }).locator('svg')
  await expect(icon).toBeVisible()

  const places = await icon.evaluate(async (svg) => {
    const seen = [svg.getBoundingClientRect().x]
    document.querySelector<HTMLElement>('header button:not([aria-haspopup])')?.click()
    for (const until = performance.now() + 400; performance.now() < until; ) {
      await new Promise(requestAnimationFrame)
      seen.push(svg.getBoundingClientRect().x)
    }

    return seen
  })

  expect(places.length).toBeGreaterThan(3)
  expect(Math.max(...places) - Math.min(...places)).toBeLessThan(1)
  await expect(page.getByRole('button', { name: 'Expand sidebar' })).toBeVisible()
})
