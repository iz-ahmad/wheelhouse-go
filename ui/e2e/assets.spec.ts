import { dirname, join } from 'node:path'
import { expect, signIn, test } from './fixtures'
import { environment, freePort, migrate, serve } from './server'

test('a new build is loaded by its new name', async ({ page, problems }) => {
  // A server may stop while the shell is still fetching ahead. An answer with
  // a status still fails the test.
  problems.allowConsole(/Failed to load resource: (?!the server responded).*\/admin\/assets\//)
  const binary = process.env.E2E_BINARY ?? ''
  const directory = dirname(binary)
  const port = await freePort()
  const env = environment(join(directory, `cache-${port}.sqlite`), port)
  migrate(binary, env)

  const requested: string[] = []
  page.on('request', (request) => requested.push(new URL(request.url()).pathname))
  const entry = async () => (await page.locator('script[type="module"]').getAttribute('src')) ?? ''
  const open = async () => {
    await page.goto(`http://127.0.0.1:${port}/admin`)
    await expect(page.getByRole('heading', { level: 1, name: 'Products' })).toBeVisible()
  }

  let server = await serve(binary, port, env, directory)
  try {
    await signIn(page, 'admin', server.url)
    await open()
    const old = await entry()
    // The old page would go on fetching ahead from the new server.
    await page.goto('about:blank')
    await server.stop()

    server = await serve(process.env.E2E_NEXT_BINARY ?? '', port, env, directory)
    requested.length = 0
    await open()

    expect(await entry()).toBe('/admin/assets/main-e2enext.js')
    expect(requested).toContain('/admin/assets/main-e2enext.js')
    expect(requested).not.toContain(old)
  } finally {
    await server.stop()
  }
})

test('English text loads one font file, from the panel', async ({ page }) => {
  const fonts: string[] = []
  page.on('request', (request) => request.resourceType() === 'font' && fonts.push(request.url()))
  await signIn(page, 'admin')
  await page.goto('/admin/products')
  await expect(page.getByRole('heading', { level: 1, name: 'Products' })).toBeVisible()
  await expect.poll(() => page.evaluate(() => document.fonts.check('14px "Inter Variable"', 'Products'))).toBe(true)

  expect(new Set(fonts).size).toBe(1)
  expect(fonts[0]).toMatch(new RegExp(`^${new URL(page.url()).origin}/admin/assets/inter-latin-wght-normal-`))
})

test('a hover color a browser can’t mix is left alone', async ({ page }) => {
  await page.goto(`${process.env.E2E_OPEN_URL}/admin/login`)

  // Every rule that mixes with relative colors must be held back by a check for them.
  const unguarded = await page.evaluate(() => {
    const found: string[] = []
    const walk = (rules: CSSRuleList, guarded: boolean) => {
      for (const rule of rules) {
        const inside = guarded || (rule instanceof CSSSupportsRule && rule.conditionText.includes('oklch(from'))
        if ('cssRules' in rule) walk((rule as CSSGroupingRule).cssRules, inside)
        if (rule instanceof CSSStyleRule && !inside && rule.style.cssText.includes('oklch(from')) found.push(rule.selectorText)
      }
    }
    for (const sheet of document.styleSheets) walk(sheet.cssRules, false)

    return found
  })

  expect(unguarded).toEqual([])
})
