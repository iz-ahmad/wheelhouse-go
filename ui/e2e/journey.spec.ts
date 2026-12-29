import { expect, expectAccessible, test } from './fixtures'

test('signing in, making, changing and deleting a product, and signing out', async ({ page, ownServer }) => {
  const heading = (name: string) => page.getByRole('heading', { level: 1, name, exact: true })
  const name = page.getByRole('textbox', { name: /^Name/ })
  const button = (label: string) => page.getByRole('button', { name: label, exact: true })

  await page.goto(`${ownServer}/admin/products`)
  await expect(heading('Sign in')).toBeVisible()
  await expectAccessible(page)
  await page.getByLabel('Email').fill('admin@example.com')
  await page.getByLabel('Password').fill('password')
  await button('Sign in').click()

  await expect(heading('Products')).toBeVisible()
  await expectAccessible(page)
  await page.getByRole('link', { name: 'New Product' }).click()
  await name.fill('Ash stool')
  await page.getByRole('combobox', { name: 'Status' }).selectOption('live')
  await expectAccessible(page)
  await button('Create').click()

  await expect(heading('Ash stool')).toBeVisible()
  await page.getByRole('main').getByRole('link', { name: 'Edit', exact: true }).click()
  await name.fill('Oak stool')
  await button('Save').click()
  await expect(heading('Oak stool')).toBeVisible()
  await expectAccessible(page)

  await button('Delete').click()
  await page.getByRole('alertdialog').getByRole('button', { name: 'Move to trash' }).click()
  await expect(heading('Products')).toBeVisible()

  await page.getByRole('button', { name: /Ada Admin|AA/ }).click()
  await page.getByRole('menuitem', { name: 'Sign out' }).click()

  await expect(heading('Sign in')).toBeVisible()
  await page.goto(`${ownServer}/admin/products`)
  await expect(heading('Sign in')).toBeVisible()
})
