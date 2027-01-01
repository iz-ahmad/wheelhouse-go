/**
 * A many-to-many field's keys, held as one text so that it compares, merges and
 * drafts as any value does. Their order says nothing, so they are sorted.
 */
export const asList = (keys: readonly string[]): string | null => (keys.length === 0 ? null : JSON.stringify([...keys].sort()))

// The text may come from a draft, which is the reader's own storage.
export function listOf(text: string | null | undefined): string[] {
  if (!text) return []
  try {
    const value: unknown = JSON.parse(text)

    return Array.isArray(value) && value.every((key) => typeof key === 'string') ? value : []
  } catch {
    return []
  }
}
