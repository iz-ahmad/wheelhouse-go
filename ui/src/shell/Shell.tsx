import { Dialog } from '@base-ui/react/dialog'
import { XIcon } from 'lucide-react'
import { lazy, type MouseEvent, Suspense, useEffect, useRef, useState } from 'react'
import { Route, Switch, useLocation } from 'wouter'
import { type Meta, type Preferences, useCounts, useSavePreferences } from '../api/queries'
import type { PanelConfig } from '../config'
import { m } from '../messages'
import { Home } from '../routes/Home'
import { NotFound } from '../routes/NotFound'
import { buttonClass } from '../ui/Button'
import { Page, type PageContext } from './context'
import { samePath } from './path'
import { Brand, Menu } from './Sidebar'
import { TopBar } from './TopBar'
import { UserMenu } from './UserMenu'

const List = lazy(() => import('../routes/List'))

interface Props {
  config: PanelConfig
  meta: Meta
  /** The Retry button had focus and is gone. */
  retried: boolean
}

export function Shell({ config, meta, retried }: Props) {
  const [location] = useLocation()
  const [drawer, setDrawer] = useState(false)
  const navigated = useRef(false)
  const [chosen, setChosen] = useState<Preferences>()
  const save = useSavePreferences()
  const preferences = chosen ?? meta.preferences
  const collapsed = preferences.sidebar === 'collapsed'
  const counts = useCounts(meta.navigation.some((item) => item.count)).data?.counts ?? {}
  // "/" moves on to the first resource by itself.
  const visitRef = useRef({
    landing: location === '/' && meta.navigation[0] ? `/${meta.navigation[0].slug}` : location,
    moved: retried,
  })
  const [page] = useState<PageContext>(() => ({ brand: meta.brand, visitRef }))

  useEffect(() => {
    const root = document.documentElement
    if (preferences.theme === 'system') {
      delete root.dataset.theme
    } else {
      root.dataset.theme = preferences.theme
    }
  }, [preferences.theme])

  const choose = (change: Partial<Preferences>) => {
    const next = { ...preferences, ...change }
    setChosen(next)
    save.mutate(next)
  }
  const open = (isOpen: boolean) => {
    navigated.current = false
    setDrawer(isOpen)
  }
  const leave = (to: string) => {
    // Choosing the current page moves nowhere, so focus goes back to the button.
    navigated.current = !samePath(to, location)
    setDrawer(false)
  }
  const skip = (event: MouseEvent) => {
    event.preventDefault()
    const main = document.getElementById('main')
    ;(main?.querySelector('h1') ?? main)?.focus()
  }
  const menu = { items: meta.navigation, counts, locale: meta.locale }

  return (
    <Page value={page}>
      <Dialog.Root open={drawer} onOpenChange={open}>
        <a href="#main" onClick={skip} className="skip-link">
          {m('skip')}
        </a>
        <div className="flex min-h-screen">
          <aside
            className={`flex shrink-0 flex-col gap-4 border-e border-line bg-panel p-2 max-lg:hidden ${collapsed ? 'w-14' : 'w-60'}`}
          >
            <Brand config={config} collapsed={collapsed} />
            <Menu {...menu} collapsed={collapsed} />
          </aside>
          <div className="flex min-w-0 grow flex-col">
            <TopBar items={meta.navigation} collapsed={collapsed} onCollapse={(to) => choose({ sidebar: to ? 'collapsed' : 'open' })}>
              <UserMenu user={meta.user} theme={preferences.theme} onTheme={(theme) => choose({ theme })} notSaved={save.isError} />
            </TopBar>
            <main id="main" tabIndex={-1} className="min-w-0 grow p-4 sm:p-6">
              <Suspense fallback={<output>{m('loading')}</output>}>
                <Switch>
                  <Route path="/">
                    <Home items={meta.navigation} />
                  </Route>
                  <Route path="/:resource">{({ resource }) => <List key={resource} slug={resource} items={meta.navigation} locale={meta.locale} />}</Route>
                  <Route>
                    <NotFound />
                  </Route>
                </Switch>
              </Suspense>
            </main>
          </div>
        </div>
        <Dialog.Portal>
          <Dialog.Backdrop className="fixed inset-0 z-10 bg-black/50" />
          <Dialog.Popup
            // The new page takes focus itself.
            finalFocus={() => !navigated.current}
            className="fixed inset-y-0 start-0 z-10 flex w-72 max-w-[85vw] flex-col gap-4 overflow-y-auto border-e border-line bg-panel p-2"
          >
            <Dialog.Title className="sr-only">{m('menu')}</Dialog.Title>
            <div className="flex items-center justify-between gap-2">
              <Brand config={config} onNavigate={leave} />
              <Dialog.Close className={buttonClass('quiet')} aria-label={m('closeMenu')}>
                <XIcon aria-hidden="true" className="size-4" />
              </Dialog.Close>
            </div>
            <Menu {...menu} onNavigate={leave} />
          </Dialog.Popup>
        </Dialog.Portal>
      </Dialog.Root>
    </Page>
  )
}
