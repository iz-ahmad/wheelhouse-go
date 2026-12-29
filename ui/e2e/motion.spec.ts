import type { Locator, Page } from '@playwright/test'
import { expect, settled, signIn, test } from './fixtures'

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

test('the filter panel moves in and out', async ({ page }) => {
  await watch(page)
  await signIn(page, 'admin')
  await page.goto('/admin/products')
  const button = page.getByRole('button', { name: 'Filters' })
  const panel = page.getByRole('dialog', { name: 'Filters' })
  await button.click()
  await expect(panel).toBeVisible()
  await page.keyboard.press('Escape')
  await expect(panel).toHaveCount(0)
  // A sheet slides up on a phone, and a popover fades in elsewhere.
  const kind = (page.viewportSize()?.width ?? 1280) < 640 ? 'dialog translate' : 'dialog opacity'
  const times = async () => (await moves(page)).filter((move) => move === kind).length
  const before = await times()

  await button.click()

  await expect(panel).toBeVisible()
  await expect.poll(times).toBeGreaterThan(before)
})

test('the palette moves in and out', async ({ page }) => {
  await watch(page)
  await signIn(page, 'admin')
  await page.goto('/admin/products')
  const button = page.getByRole('banner').getByRole('button', { name: 'Search' })
  const palette = page.getByRole('dialog', { name: 'Search pages and records' })
  await button.click()
  // Closed before it has faded in at all, it would have nothing to fade out.
  await expect(palette).toHaveCSS('opacity', '1')
  const times = async () => (await moves(page)).filter((move) => move === 'dialog opacity').length
  await expect.poll(times).toBeGreaterThan(0)
  const before = await times()

  await page.keyboard.press('Escape')

  await expect.poll(times).toBeGreaterThan(before)
  await expect(palette).toHaveCount(0)
})

test('the views menu and the column picker move in and out', async ({ page }) => {
  await watch(page)
  await signIn(page, 'admin')
  await page.goto('/admin/products')
  const popups = [
    [page.locator('button[data-views]'), page.getByRole('menu'), 'menu opacity'],
    [page.getByRole('button', { name: 'Columns' }), page.getByRole('dialog', { name: 'Columns' }), 'dialog opacity'],
  ] as const
  for (const [button, popup, kind] of popups) {
    // The first opening may still be waiting for the script.
    await button.click()
    await expect(popup).toBeVisible()
    await page.keyboard.press('Escape')
    await expect(popup).toHaveCount(0)
    const times = async () => (await moves(page)).filter((move) => move === kind).length
    const before = await times()

    await button.click()

    await expect(popup).toBeVisible()
    await expect.poll(times).toBeGreaterThan(before)
    await page.keyboard.press('Escape')
    await expect(popup).toHaveCount(0)
  }
})

test('the view dialogs move out as well as in', async ({ page, ownServer }) => {
  await watch(page)
  await signIn(page, 'admin', ownServer)
  await page.goto(`${ownServer}/admin/products?tab=drafts`)
  const button = page.locator('button[data-views]')
  const leaves = async (dialog: Locator, kind: string) => {
    await expect(dialog).toBeVisible()
    await settled(page)
    const times = async () => (await moves(page)).filter((move) => move === kind).length
    await expect.poll(times).toBeGreaterThan(0)
    const before = await times()

    await page.keyboard.press('Escape')

    // It leaves the accessibility tree before it has finished moving.
    await expect.poll(times).toBeGreaterThan(before)
    await expect(dialog).toHaveCount(0)
  }

  await button.click()
  await page.getByRole('menuitem', { name: 'Save this view…' }).click()
  await leaves(page.getByRole('dialog', { name: 'Save this view' }), 'dialog opacity')
  await button.click()
  await page.getByRole('menuitem', { name: 'Save this view…' }).click()
  await page.getByRole('textbox', { name: 'Name' }).fill('Moving')
  await page.keyboard.press('Enter')
  await expect(button).toHaveText('Moving')
  await button.click()
  await page.getByRole('menuitem', { name: 'Delete' }).click()
  await leaves(page.getByRole('alertdialog', { name: 'Delete “Moving”?' }), 'alertdialog opacity')
})

test('nothing moves for someone who asked for less motion', async ({ page, ownServer }) => {
  await page.emulateMedia({ reducedMotion: 'reduce' })
  await watch(page)
  await signIn(page, 'admin', ownServer)
  await page.goto(`${ownServer}/admin/products/1/edit`)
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

  await page.goto(`${ownServer}/admin/products`)
  await page.getByRole('button', { name: 'Filters' }).click()
  await expect(page.getByRole('dialog', { name: 'Filters' })).toBeVisible()
  await page.keyboard.press('Escape')
  await expect(page.getByRole('dialog', { name: 'Filters' })).toHaveCount(0)

  await page.locator('button[data-views]').click()
  await expect(page.getByRole('menu')).toBeVisible()
  await page.getByRole('menuitem', { name: 'Save this view…' }).click()
  await expect(page.getByRole('dialog', { name: 'Save this view' })).toBeVisible()
  await page.keyboard.press('Escape')
  await expect(page.getByRole('dialog', { name: 'Save this view' })).toHaveCount(0)
  await page.getByRole('button', { name: 'Columns' }).click()
  await expect(page.getByRole('dialog', { name: 'Columns' })).toBeVisible()
  await page.keyboard.press('Escape')
  await page.getByRole('button', { name: /^Edit Stock for / }).first().click()
  await expect(page.getByRole('textbox', { name: /^Stock for / })).toBeFocused()
  await page.keyboard.press('Escape')

  await page.goto(`${ownServer}/admin/products/4`)
  await page.getByRole('button', { name: 'Edit Category' }).click()
  await page.getByRole('combobox', { name: /^Category/ }).click()
  await expect(page.getByRole('option', { name: 'Kitchen' })).toBeVisible()
  await page.keyboard.press('Escape')
  await page.getByRole('button', { name: 'Cancel' }).click()

  expect(await moves(page)).toEqual([])
})

test('a menu closed while it opens goes away', async ({ page }) => {
  await signIn(page, 'admin')
  await page.goto('/admin/products')
  await user(page).click()
  // The first open fetches the menu's script, and there is nothing to close before it lands.
  await expect(menu(page)).toBeVisible()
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
    for (const until = performance.now() + 400; performance.now() < until || seen.length < 5; ) {
      await new Promise(requestAnimationFrame)
      seen.push(svg.getBoundingClientRect().x)
    }

    return seen
  })

  expect(Math.max(...places) - Math.min(...places)).toBeLessThan(1)
  await expect(page.getByRole('button', { name: 'Expand sidebar' })).toBeVisible()
})

test('the tab line slides to the tab', async ({ page }) => {
  await watch(page)
  await signIn(page, 'admin')
  await page.goto('/admin/products/1/edit')
  const line = page.locator('[data-tab-line]')
  const under = (name: string) =>
    expect
      .poll(async () => {
        const [a, b] = [await line.boundingBox(), await page.getByRole('tab', { name }).boundingBox()]
        return a && b && Math.max(Math.abs(a.x - b.x), Math.abs(a.width - b.width))
      })
      .toBeLessThan(2)
  await under('Details')
  const before = (await moves(page)).length

  await page.getByRole('tab', { name: 'Stock' }).click()

  await under('Stock')
  expect((await moves(page)).slice(before).filter((move) => /inset-inline-start|left/.test(move))).not.toEqual([])
  await page.evaluate(() => (document.documentElement.dir = 'rtl'))
  await page.getByRole('tab', { name: 'Details' }).click()
  await under('Details')
  await page.getByRole('tab', { name: 'Stock' }).click()
  await under('Stock')
})

test('what slides starts from the reading side', async ({ page }) => {
  await signIn(page, 'admin')
  await page.goto('/admin/suppliers/new')
  const toggle = page.getByRole('switch', { name: 'Active' })
  await expect(toggle).toBeVisible()
  const knob = () => toggle.evaluate((element) => getComputedStyle(element).backgroundPositionX)
  await toggle.setChecked(false)
  await expect.poll(knob).toBe('2px')
  await page.evaluate(() => (document.documentElement.dir = 'rtl'))
  await expect.poll(knob).not.toBe('2px')
  await toggle.setChecked(true)
  await expect.poll(knob).toBe('2px')

  if (mobile(page)) {
    await page.goto('/admin/products')
    await page.evaluate(() => (document.documentElement.dir = 'rtl'))
    await page.getByRole('button', { name: 'Open menu' }).click()
    const drawer = page.getByRole('dialog')
    await expect(drawer).toBeInViewport({ ratio: 1 })
    const from = await drawer.evaluate((element) => {
      element.setAttribute('data-starting-style', '')
      return getComputedStyle(element).getPropertyValue('translate')
    })
    expect(from).not.toMatch(/^-/)
  }
})

// The transitions that started, by what they belong to. A popup is taken away as
// its last one finishes, before the end of it can be heard.
async function watchRuns(page: Page) {
  await page.addInitScript(() => {
    const runs: string[] = []
    Object.assign(window, { runs })
    document.addEventListener(
      'transitionrun',
      (event) => {
        const target = event.target as Element
        const owner = target.closest('[data-notice], [data-tooltip], [role], dialog')
        const kind = owner?.matches('[data-notice]')
          ? 'notice'
          : owner?.matches('[data-tooltip]')
            ? 'tooltip'
            : (owner?.getAttribute('role') ?? (owner ?? target).tagName.toLowerCase())
        if ((owner ?? target) === target) runs.push(`${kind} ${event.propertyName}`)
      },
      true,
    )
  })
}
const started = (page: Page, what: string) => () =>
  page.evaluate((wanted) => (window as unknown as { runs: string[] }).runs.filter((run) => run === wanted).length, what)

// Holds a part's script back until the returned function is called.
async function holdScript(page: Page, name: string) {
  let release = () => {}
  const gate = new Promise<void>((resolve) => (release = resolve))
  await page.route(`**/assets/${name}-*.js`, async (route) => {
    await gate
    await route.continue()
  })

  return release
}

async function openProduct(page: Page, server: string) {
  await watchRuns(page)
  await signIn(page, 'admin', server)
  await page.goto(`${server}/admin/products/1/edit`)
  await expect(page.getByRole('textbox', { name: /^Name/ })).toBeVisible()
}

const openServer = () => process.env.E2E_OPEN_URL as string

// Moves in when it opens, and out before it is gone.
async function movesInAndOut(page: Page, what: string, popup: Locator, close: () => Promise<void>) {
  await expect(popup).toBeVisible()
  await expect.poll(started(page, what)).toBe(1)
  // Closed before the way in has advanced, there is nothing to move out.
  await settled(page)
  await close()
  await expect(popup).toHaveCount(0)
  expect(await started(page, what)()).toBe(2)
}

test('the delete question moves in and out', async ({ page }) => {
  await openProduct(page, openServer())
  await page.getByRole('button', { name: 'Delete' }).click()

  await movesInAndOut(page, 'alertdialog opacity', page.getByRole('alertdialog'), () =>
    page.getByRole('button', { name: 'Cancel' }).click(),
  )
})

test('a row’s menu and an action’s dialog move in and out', async ({ page }) => {
  await watchRuns(page)
  await signIn(page, 'admin', openServer())
  await page.goto(`${openServer()}/admin/products`)
  const trigger = page.getByRole('button', { name: 'Actions for Jute rug' })
  await trigger.click()
  await expect(page.getByRole('menuitem', { name: 'Archive' })).toBeVisible()

  await movesInAndOut(page, 'menu opacity', menu(page), () => page.keyboard.press('Escape'))

  await trigger.click()
  await page.getByRole('menuitem', { name: 'Archive' }).click()
  await movesInAndOut(page, 'alertdialog opacity', page.getByRole('alertdialog'), () =>
    page.getByRole('button', { name: 'Cancel' }).click(),
  )
})

test('a selection’s dialog moves in and out', async ({ page }) => {
  await watchRuns(page)
  await signIn(page, 'admin', openServer())
  await page.goto(`${openServer()}/admin/products`)
  await page.getByRole('checkbox', { name: 'Select Jute rug' }).check()
  await page.getByRole('region', { name: 'Selection' }).getByRole('button', { name: 'Actions' }).click()
  await page.getByRole('menuitem', { name: 'Archive' }).click()

  await movesInAndOut(page, 'alertdialog opacity', page.getByRole('alertdialog'), () =>
    page.getByRole('button', { name: 'Cancel' }).click(),
  )
})

test('the question before leaving moves in the first time', async ({ page }) => {
  await openProduct(page, openServer())
  await page.getByRole('textbox', { name: /^Name/ }).fill('Not saved')
  await page.getByRole('navigation', { name: 'Breadcrumb' }).getByRole('link', { name: 'Products' }).click()

  await movesInAndOut(page, 'alertdialog opacity', page.getByRole('alertdialog'), () =>
    page.getByRole('button', { name: 'Stay' }).click(),
  )
})

test('the question about two people’s changes moves in and out', async ({ page, ownServer, browser, problems }) => {
  problems.allowConsole(/status of 409/)
  const other = await (await browser.newContext()).newPage()
  await openProduct(page, ownServer)
  await openProduct(other, ownServer)
  await other.getByRole('textbox', { name: /^Name/ }).fill('Theirs')
  await other.getByRole('button', { name: 'Save', exact: true }).click()
  await expect(other.getByText('Changes saved.')).toBeVisible()
  await other.context().close()
  await page.getByRole('textbox', { name: /^Name/ }).fill('Mine')
  await page.getByRole('button', { name: 'Save', exact: true }).click()
  const question = page.getByRole('alertdialog')

  await movesInAndOut(page, 'alertdialog opacity', question, () => question.getByRole('button', { name: 'Cancel' }).click())
})

test('a menu opened before its script arrives still moves in', async ({ page }) => {
  const release = await holdScript(page, 'UserMenu')
  await openProduct(page, openServer())
  await user(page).click()
  release()

  await expect(menu(page)).toBeVisible()

  await expect.poll(started(page, 'menu opacity')).toBe(1)
})

test('a picker opened before its script arrives still moves in', async ({ page }) => {
  const release = await holdScript(page, 'Picker')
  await openProduct(page, openServer())
  await page.getByRole('combobox', { name: /^Category/ }).click()
  release()

  await expect(page.getByRole('option', { name: 'Kitchen' })).toBeVisible()

  await expect.poll(started(page, 'dialog opacity')).toBe(1)
})

test('a drawer opened before its script arrives still moves in', async ({ page }) => {
  test.skip(!mobile(page), 'large screens have a sidebar')
  const release = await holdScript(page, 'Drawer')
  await openProduct(page, openServer())
  await page.getByRole('button', { name: 'Open menu' }).click()
  release()

  await movesInAndOut(page, 'dialog translate', page.getByRole('dialog'), () =>
    page.getByRole('button', { name: 'Close menu' }).click(),
  )
})

test('a tooltip fades in and out', async ({ page }) => {
  test.skip(mobile(page), 'touch has no tooltip')
  await watchRuns(page)
  await signIn(page, 'admin', openServer())
  await page.goto(`${openServer()}/admin/products`)
  const tooltip = page.locator('[data-tooltip]')
  await page.getByRole('button', { name: '2 hours ago' }).first().hover()
  await expect(tooltip).toBeVisible()
  await expect.poll(started(page, 'tooltip opacity')).toBe(1)
  // Left while it is still unseen, it would have nothing to fade from.
  await expect(tooltip).toHaveCSS('opacity', '1')

  await page.mouse.move(2, 400)

  await expect.poll(started(page, 'tooltip opacity')).toBe(2)
  await expect(tooltip).toBeHidden()
})

test('the cover for a lost session fades in and out', async ({ page, ownServer, context, problems }) => {
  problems.allowConsole(/status of 401/)
  await openProduct(page, ownServer)
  await page.getByRole('textbox', { name: /^Name/ }).fill('Kept words')
  await context.clearCookies()
  await page.evaluate(() => window.dispatchEvent(new Event('focus')))
  const cover = page.locator('dialog')
  await expect(cover).toBeVisible()
  await expect.poll(started(page, 'dialog opacity')).toBe(1)
  await signIn(page, 'admin', ownServer)

  await page.getByRole('button', { name: 'Continue' }).click()

  await expect(cover).toHaveCount(0)
  expect(await started(page, 'dialog opacity')()).toBe(2)
})

test('the delete question fades out before the list replaces it', async ({ page, ownServer }) => {
  await openProduct(page, ownServer)
  await page.getByRole('button', { name: 'Delete' }).click()
  const question = page.getByRole('alertdialog')
  await expect.poll(started(page, 'alertdialog opacity')).toBe(1)

  await question.getByRole('button', { name: 'Move to trash' }).click()

  await expect(page.getByRole('heading', { level: 1, name: 'Products' })).toBeVisible()
  await expect(page.getByText(/ is in the trash\.$/)).toBeVisible()
  expect(await started(page, 'alertdialog opacity')()).toBe(2)
})

test('the question to delete for good fades out before the list replaces it', async ({ page, ownServer }) => {
  await openProduct(page, ownServer)
  await page.getByRole('button', { name: 'Delete' }).click()
  await page.getByRole('alertdialog').getByRole('button', { name: 'Move to trash' }).click()
  await expect(page.getByRole('heading', { level: 1, name: 'Products' })).toBeVisible()
  await page.getByRole('navigation', { name: 'Products' }).getByRole('link', { name: 'Trash' }).click()
  await page.getByRole('table').getByRole('link').first().click()
  const times = started(page, 'alertdialog opacity')
  const before = await times()
  await page.getByRole('main').getByRole('button', { name: 'Delete for good' }).click()
  const question = page.getByRole('alertdialog')
  // It can be seen before its way in is recorded.
  await expect.poll(times).toBe(before + 1)
  await settled(page)

  await question.getByRole('button', { name: 'Delete for good' }).click()

  await expect(page.getByText(/ is deleted for good\.$/)).toBeVisible()
  expect(await times()).toBe(before + 2)
})

test('the open list of a select moves in and out', async ({ page, browserName }) => {
  test.skip(browserName !== 'chromium', 'other browsers draw or close their list themselves')
  await openProduct(page, openServer())
  const status = page.getByRole('combobox', { name: 'Status' })
  // The list sends no events of its own, so its opacity is read frame by frame.
  await status.evaluate((select) => {
    const seen: number[] = []
    Object.assign(window, { seen })
    const look = () => {
      seen.push(Number(getComputedStyle(select, '::picker(select)').opacity))
      requestAnimationFrame(look)
    }
    look()
  })
  const now = () => page.evaluate(() => (window as unknown as { seen: number[] }).seen.at(-1))
  const halfway = () =>
    page.evaluate(() => (window as unknown as { seen: number[] }).seen.splice(0).filter((one) => one > 0 && one < 1).length)

  await status.click()
  await expect.poll(now).toBe(1)
  expect(await halfway()).toBeGreaterThan(0)

  await page.keyboard.press('Escape')

  await expect.poll(now).toBe(0)
  expect(await halfway()).toBeGreaterThan(0)
})
