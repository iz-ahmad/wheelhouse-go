/** The router matches a path with or without its trailing slash. */
export function samePath(a: string, b: string) {
  const trim = (path: string) => path.replace(/\/+$/, '')

  return trim(a) === trim(b)
}
