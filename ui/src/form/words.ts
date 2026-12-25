/** A name inside a sentence: English starts it in lower case, unless it has another capital. */
export function inSentence(name: string, locale: string): string {
  const [first = ''] = name.split(' ')
  if (!locale.startsWith('en') || /\p{Lu}/u.test(Array.from(first).slice(1).join(''))) {
    return name
  }

  return name.charAt(0).toLowerCase() + name.slice(1)
}
