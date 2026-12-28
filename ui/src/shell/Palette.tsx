import { Autocomplete } from '@base-ui/react/autocomplete'
import { Dialog } from '@base-ui/react/dialog'
import { ArrowRightIcon, SearchIcon, XIcon } from 'lucide-react'
import { type MouseEvent, useMemo, useRef, useState } from 'react'
import { Link, useLocation } from 'wouter'
import { ApiError } from '../api/client'
import { type NavigationItem, useSearch } from '../api/queries'
import { inSentence } from '../form/words'
import { longestSearch } from '../list/listState'
import { m } from '../messages'
import { buttonClass } from '../ui/Button'
import { backdropClass } from '../ui/Confirm'
import { Icon } from '../ui/Icon'
import { useArrived } from '../ui/motion'
import { useSettled } from '../ui/useSettled'
import { inMenuOrder, matchingActions, matchingPages } from './pages'
import { samePath } from './path'
import { isUnsaved } from './unsaved'

interface Entry {
  id: string
  to: string
  title: string
  detail?: string
  /** A resource's icon, or none for the way to the rest of a list. */
  icon?: string
  /** The page action for the list to ask about or run. */
  run?: string | undefined
}

interface Group {
  id: string
  label: string
  items: Entry[]
}

interface Props {
  open: boolean
  onClose: () => void
  items: NavigationItem[]
  locale: string
}

export default function Palette({ open, onClose, items, locale }: Props) {
  const arrived = useArrived()
  const [location] = useLocation()
  const [text, setText] = useState('')
  const input = useRef<HTMLInputElement>(null)
  // The page that opens takes the focus itself.
  const navigated = useRef(false)
  const query = text.trim()
  const settled = useSettled(query)
  const search = useSearch(settled)
  // Nothing found for earlier text is shown, or can be chosen.
  const current = query !== '' && settled === query
  const answer = current ? search.data : undefined
  const failure = current && !search.isFetching ? search.error : null
  const searching = query !== '' && !answer && !failure

  const groups = useMemo(() => {
    const out: Group[] = []
    const pages = matchingPages(items, query)
    if (pages.length > 0) {
      out.push({
        id: 'pages',
        label: m('pages'),
        items: pages.map((page) => ({ id: page.slug, to: `/${page.slug}`, title: page.label, icon: page.icon })),
      })
    }
    const doing = matchingActions(items, query, (item) => m('newOne', { name: inSentence(item.singular, locale) }))
    if (doing.length > 0) {
      out.push({
        id: 'actions',
        label: m('actions'),
        items: doing.map((one) => ({
          id: `${one.slug}!${one.action ?? ''}`,
          to: one.action === undefined ? `/${one.slug}/new` : `/${one.slug}`,
          title: one.label,
          // "New product" says which already.
          detail: one.action === undefined ? undefined : one.resource,
          icon: one.icon,
          run: one.action,
        })),
      })
    }
    const order = inMenuOrder(items).map((item) => item.slug)
    for (const found of [...(answer?.groups ?? [])].sort((a, b) => order.indexOf(a.slug) - order.indexOf(b.slug))) {
      const icon = items.find((item) => item.slug === found.slug)?.icon ?? 'table'
      const entries: Entry[] = found.hits.map((hit) => ({
        id: `${found.slug}/${hit.key}`,
        to: `/${found.slug}/${encodeURIComponent(hit.key)}`,
        title: hit.title,
        detail: hit.detail,
        icon,
      }))
      if (found.more) {
        const list = new URLSearchParams({ search: query })
        // A list opens on its first tab, which may not show every match.
        if (found.tab) list.set('tab', found.tab)
        entries.push({
          id: `${found.slug}?`,
          to: `/${found.slug}?${list}`,
          title: m(found.partial ? 'searchIn' : 'seeAll', { name: found.label }),
        })
      }
      out.push({ id: `records ${found.slug}`, label: found.label, items: entries })
    }

    return out
  }, [items, locale, query, answer])

  const found = groups.reduce((sum, group) => sum + group.items.filter((item) => item.icon !== undefined).length, 0)
  const missing = answer?.missing ?? []
  const said = () => {
    if (searching) return m('searching')
    if (failure) return failure instanceof ApiError && failure.status === 429 ? m('tooManySearches') : failure.message
    if (!answer) return ''
    if (missing.length > 0) return m('couldntSearch', { name: missing.join(', ') })

    return found === 0 ? m('nothingFound') : ''
  }
  // A page action on the list that is open keeps its search, tab and filters.
  const hrefOf = ({ to, run }: Entry) => (run !== undefined && samePath(to, location) ? `${to}${window.location.search}` : to)
  const choose = (event: MouseEvent, { to, run }: Entry) => {
    // A new tab leaves this page, and the palette, as they are.
    if (event.ctrlKey || event.metaKey || event.shiftKey || event.button !== 0) return
    // A form that asks before leaving gets the focus back if the answer is no.
    // An action's question takes the focus too, even on the page that is open.
    navigated.current = !isUnsaved() && (run !== undefined || !samePath(to.split('?')[0] ?? to, location))
    onClose()
  }

  return (
    <Dialog.Root
      open={arrived && open}
      onOpenChange={(next) => !next && onClose()}
      onOpenChangeComplete={(next) => {
        if (next) {
          navigated.current = false
        } else {
          setText('')
        }
      }}
    >
      <Dialog.Portal>
        <Dialog.Backdrop className={backdropClass} />
        <Dialog.Popup
          initialFocus={input}
          finalFocus={() => !navigated.current}
          className="card pop fixed inset-x-3 top-3 z-30 mx-auto flex max-h-[calc(100dvh-1.5rem)] max-w-xl flex-col overflow-hidden shadow-pop [--pop:var(--wh-slow)] sm:top-[10dvh] sm:max-h-[min(32rem,80dvh)]"
        >
          <Dialog.Title className="sr-only">{m('searchPanel')}</Dialog.Title>
          <Autocomplete.Root
            inline
            open
            mode="none"
            autoHighlight="always"
            keepHighlight
            items={groups}
            itemToStringValue={(entry: Entry) => entry.title}
            value={text}
            onValueChange={(next, details) => details.reason !== 'item-press' && setText(next)}
          >
            <div className="flex items-center gap-2 border-b border-line p-2">
              <SearchIcon aria-hidden="true" className="ms-2 size-4 shrink-0 text-muted" />
              <Autocomplete.Input
                ref={input}
                aria-label={m('search')}
                placeholder={m('searchPanel')}
                maxLength={longestSearch}
                dir="auto"
                // In an empty box, Space would open what is highlighted.
                onKeyDown={(event) => event.key === ' ' && event.currentTarget.value === '' && event.preventBaseUIHandler()}
                className="min-h-10 min-w-0 grow bg-transparent outline-none"
              />
              <Dialog.Close className={buttonClass('quiet')} aria-label={m('close')}>
                <XIcon aria-hidden="true" className="size-4" />
              </Dialog.Close>
            </div>
            <Autocomplete.List className="min-h-0 overflow-y-auto p-2 empty:hidden">
              {(group: Group) => (
                <Autocomplete.Group key={group.id} items={group.items} className="not-first:mt-2">
                  <Autocomplete.GroupLabel className="px-2 py-1 text-xs font-medium text-muted wrap-anywhere">
                    {group.label}
                  </Autocomplete.GroupLabel>
                  <Autocomplete.Collection>
                    {(entry: Entry) => (
                      <Autocomplete.Item
                        key={entry.id}
                        value={entry}
                        className="menu-item min-h-10 scroll-my-2"
                        render={
                          <Link
                            href={hrefOf(entry)}
                            // The same address again would make Back need a second press.
                            replace={entry.run !== undefined && samePath(entry.to, location)}
                            state={entry.run === undefined ? undefined : { action: entry.run }}
                            onClick={(event: MouseEvent) => choose(event, entry)}
                          />
                        }
                      >
                        {entry.icon === undefined ? (
                          <ArrowRightIcon aria-hidden="true" className="size-4 shrink-0 text-muted rtl:-scale-x-100" />
                        ) : (
                          <Icon name={entry.icon} className="size-4 shrink-0 text-muted" />
                        )}
                        <span dir="auto" className="min-w-0 truncate">
                          {entry.title}
                        </span>
                        {entry.detail && (
                          <span dir="auto" className="min-w-0 shrink-[2] truncate text-muted">
                            {entry.detail}
                          </span>
                        )}
                      </Autocomplete.Item>
                    )}
                  </Autocomplete.Collection>
                </Autocomplete.Group>
              )}
            </Autocomplete.List>
            <Autocomplete.Status>
              {said() !== '' ? (
                <p className="px-4 py-3 text-muted wrap-anywhere">{said()}</p>
              ) : (
                answer && <span className="sr-only">{m('resultCount', { count: found })}</span>
              )}
              {answer && missing.length > 0 && <span className="sr-only">{m('resultCount', { count: found })}</span>}
            </Autocomplete.Status>
            {failure && (
              <div className="px-4 pb-3">
                <button
                  type="button"
                  className={buttonClass()}
                  onClick={() => {
                    void search.refetch()
                    input.current?.focus()
                  }}
                >
                  {m('retry')}
                </button>
              </div>
            )}
          </Autocomplete.Root>
        </Dialog.Popup>
      </Dialog.Portal>
    </Dialog.Root>
  )
}
