import { csrfToken } from '../api/client'

/** Signs out with a real form post, so the browser follows the answer to the sign-in page. */
export function signOut(to: string): void {
  const form = document.createElement('form')
  form.method = 'post'
  form.action = to
  const token = document.createElement('input')
  token.type = 'hidden'
  token.name = '_token'
  token.value = csrfToken()
  form.append(token)
  document.body.append(form)
  form.submit()
}
