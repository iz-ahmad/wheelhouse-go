/** The router matches a path with or without its trailing slash. */
export function samePath(a: string, b: string) {
  const trim = (path: string) => path.replace(/\/+$/, '')

  return trim(a) === trim(b)
}

/** Whether the path is below the resource, such as one of its records. */
export const within = (path: string, resource: string) => path.startsWith(`${resource}/`) && !samePath(path, resource)

/** The address's last part, or one before it, decoded: the router leaves an encoded slash as it is. */
export function segment(before = 0): string {
  const part = window.location.pathname.split('/').filter(Boolean).at(-1 - before) ?? ''
  try {
    return decodeURIComponent(part)
  } catch {
    return part
  }
}
