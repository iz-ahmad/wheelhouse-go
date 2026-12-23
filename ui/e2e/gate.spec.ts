import { expect, expectAccessible, shot, signIn, test } from './fixtures'

const denied = "You don't have access to this panel."

for (const { name, server, who, status, heading } of [
  { name: 'closed_panel', server: 'E2E_CLOSED_URL', who: 'admin', status: 403, heading: denied },
  { name: 'member', server: 'E2E_OPEN_URL', who: 'member', status: 403, heading: denied },
  {
    name: 'guest',
    server: 'E2E_OPEN_URL',
    who: undefined,
    status: 401,
    heading: 'Sign in to the application to open this panel.',
  },
] as const) {
  test(`${name.replace('_', ' ')} gets the notice page`, async ({ page, problems }) => {
    problems.allowConsole(/status of 40[13]/)
    const url = process.env[server]
    if (who) {
      await signIn(page, who, url)
    }

    const response = await page.goto(`${url}/admin`)

    expect(response?.status()).toBe(status)
    await expect(page.getByRole('heading', { level: 1, name: heading })).toBeVisible()
    // The message is set in the page, not pushed against its corner.
    const box = await page.getByRole('heading', { level: 1 }).boundingBox()
    expect(Math.min(box!.x, box!.y)).toBeGreaterThanOrEqual(16)
    await expectAccessible(page)
    await shot(page, 'panel_access', name)
  })
}

test('the policy keeps an injected script from running', async ({ page, problems }) => {
  problems.allowConsole(/Content.Security.Policy|Refused to execute/i)
  await signIn(page, 'admin')
  // Script in the page's own HTML, as an injection through unescaped data
  // would be, under the headers the panel sends.
  await page.route('**/admin', async (route) => {
    const response = await route.fetch()
    const body = (await response.text()).replace('</body>', '<script>window.injected = true</script></body>')
    await route.fulfill({ response, body })
  })

  await page.goto('/admin')

  // The panel's own script still runs.
  await expect(page.getByRole('heading', { name: 'wheelhouse-go is ready' })).toBeVisible()
  expect(await page.evaluate(() => 'injected' in window)).toBe(false)
  await expect.poll(() => problems.violations.length).toBe(1)
  expect(problems.violations.splice(0)[0]).toContain('script-src')
})
