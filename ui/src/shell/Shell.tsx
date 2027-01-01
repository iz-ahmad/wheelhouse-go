import { lazy, type MouseEvent, Suspense, useCallback, useEffect, useMemo, useRef, useState } from 'react'
import { Redirect, Route, Switch, useLocation } from 'wouter'
import { type Meta, type Preferences, useCounts, useSavePreferences } from '../api/queries'
import type { PanelConfig } from '../config'
import { browserStorage, pruneDrafts } from '../form/draft'
import { m } from '../messages'
import { Home } from '../routes/Home'
import { NotFound } from '../routes/NotFound'
import { type Watched, Watching } from '../tasks/watching'
import { PageSkeleton } from '../ui/Skeleton'
import { Tips } from '../ui/Tips'
import { type Crumb, Page, type PageContext } from './context'
import { LeaveGuard } from './LeaveGuard'
import { NoticeArea, Notices } from './Notices'
import { useOnDemand } from './onDemand'
import { samePath, segment } from './path'
import { SearchButton } from './SearchButton'
import { type Shortcut, Shortcuts, useShortcut } from './shortcuts'
import { Brand, Menu } from './Sidebar'
import { TopBar } from './TopBar'
import { UserButton } from './UserButton'

const loadDrawer = () => import('./Drawer')
const loadPalette = () => import('./Palette')
const loadShortcuts = () => import('./Shortcuts')
const List = lazy(() => import('../routes/List'))
const CreatePage = lazy(() => import('../routes/Create'))
const RecordPage = lazy(() => import('../routes/Record'))
const TrashedPage = lazy(() => import('../routes/Trashed'))
const TasksPage = lazy(() => import('../routes/Tasks'))
// One that didn't arrive only leaves the news untold: the tasks page has it.
const Watch = lazy(() => import('../tasks/Watch').catch(() => ({ default: () => null })))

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
  const menuButton = useRef<HTMLButtonElement>(null)
  const [Drawer, fetchDrawer, askDrawer] = useOnDemand(loadDrawer)
  const [palette, setPalette] = useState(false)
  const searchButton = useRef<HTMLButtonElement>(null)
  const [Palette, fetchPalette, askPalette] = useOnDemand(loadPalette)
  const [listing, setListing] = useState(false)
  const [listed, setListed] = useState<ReadonlySet<Shortcut>>(new Set<Shortcut>())
  const [ShortcutList, , askShortcuts] = useOnDemand(loadShortcuts)
  const [here] = useState(() => new Map<Shortcut, number>())
  const [chosen, setChosen] = useState<Preferences>()
  const save = useSavePreferences()
  const preferences = chosen ?? meta.preferences
  const collapsed = preferences.sidebar === 'collapsed'
  const single = preferences.shortcuts === 'on'
  const shortcuts = useMemo(() => ({ on: single, here }), [single, here])
  const counts = useCounts(meta.navigation.some((item) => item.count)).data?.counts ?? {}
  // "/" moves on to the first resource by itself.
  const visitRef = useRef({
    landing: location === '/' && meta.navigation[0] ? `/${meta.navigation[0].slug}` : location,
    moved: retried,
  })
  const [crumb, setCrumb] = useState<Crumb>()
  const [watched, setWatched] = useState<Watched>({ exports: [], runs: [] })
  const watch = useCallback((of: keyof Watched, id: number) => setWatched((now) => ({ ...now, [of]: [...now[of], id] })), [])
  const ended = useCallback(
    (of: keyof Watched, ids: number[]) => setWatched((now) => ({ ...now, [of]: now[of].filter((id) => !ids.includes(id)) })),
    [],
  )
  const [page] = useState<PageContext>(() => ({ brand: meta.brand, visitRef, owner: { path: config.path, user: meta.user.id }, setCrumb }))

  useEffect(() => {
    const storage = browserStorage()
    if (storage) pruneDrafts(storage, new Date())
  }, [])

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
  const open = () => {
    navigated.current = false
    setDrawer(true)
    void askDrawer().then((arrived) => arrived || setDrawer(false))
  }
  const leave = (to: string) => {
    // Choosing the current page moves nowhere, so focus goes back to the button.
    navigated.current = !samePath(to, location)
    setDrawer(false)
  }
  const summon = () => {
    setPalette(true)
    void askPalette().then((arrived) => arrived || setPalette(false))
  }
  const list = () => {
    // As the page under the list has it.
    setListed(new Set([...here].flatMap(([shortcut, count]) => (count > 0 ? [shortcut] : []))))
    setListing(true)
    void askShortcuts().then((arrived) => arrived || setListing(false))
  }
  const skip = (event: MouseEvent) => {
    event.preventDefault()
    const main = document.getElementById('main')
    ;(main?.querySelector('h1') ?? main)?.focus()
  }
  const menu = { items: meta.navigation, counts, locale: meta.locale }

  return (
    <Page value={page}>
      <Shortcuts value={shortcuts}>
      <Notices lasts={config.noticeFor}>
        <ListKey onPress={list} />
        {watched.exports.length + watched.runs.length > 0 && (
          <Suspense fallback={null}>
            <Watch apiBase={config.apiBase} locale={meta.locale} watched={watched} onDone={ended} />
          </Suspense>
        )}
        <LeaveGuard />
        <Tips />
        <a href="#main" onClick={skip} className="skip-link">
          {m('skip')}
        </a>
        <div className="flex min-h-screen">
          <aside
            className={`sticky top-0 flex h-dvh shrink-0 flex-col gap-5 overflow-x-hidden overflow-y-auto p-3 transition-[width] duration-(--wh-slow) max-lg:hidden ${collapsed ? 'w-16 [scrollbar-width:none]' : 'w-64'}`}
          >
            <Brand config={config} collapsed={collapsed} />
            <Menu {...menu} collapsed={collapsed} />
          </aside>
          <div className="flex min-w-0 grow flex-col">
            <TopBar
              items={meta.navigation}
              collapsed={collapsed}
              crumb={crumb}
              onCollapse={(to) => choose({ sidebar: to ? 'collapsed' : 'open' })}
              menu={{ open: drawer, button: menuButton, onOpen: open, onIntent: () => void fetchDrawer() }}
            >
              <SearchButton ref={searchButton} open={palette} onOpen={summon} onIntent={() => void fetchPalette()} />
              <UserButton
                user={meta.user}
                theme={preferences.theme}
                onTheme={(theme) => choose({ theme })}
                notSaved={save.isError}
                signOutTo={config.signOut}
                tasks={meta.tasks}
                onShortcuts={list}
              />
            </TopBar>
            <main id="main" tabIndex={-1} className="mx-auto w-full max-w-7xl min-w-0 grow px-4 pt-2 pb-8 sm:px-6 lg:px-8">
              <NoticeArea />
              <Suspense fallback={<PageSkeleton />}>
                <Watching value={watch}>
                  <Switch>
                    <Route path="/">
                      <Home items={meta.navigation} />
                    </Route>
                    <Route path="/tasks">
                      <TasksPage apiBase={config.apiBase} locale={meta.locale} />
                    </Route>
                    {/* Where the page was before runs joined it. */}
                    <Route path="/exports">
                      <Redirect to="/tasks" replace />
                    </Route>
                    <Route path="/:resource">{({ resource }) => <List key={resource} slug={resource} items={meta.navigation} locale={meta.locale} />}</Route>
                    <Route path="/:resource/new">{({ resource }) => <CreatePage key={resource} slug={resource} locale={meta.locale} />}</Route>
                    <Route path="/:resource/:key">
                      {({ resource }) => (
                        <RecordPage key={location} slug={resource} recordKey={segment()} items={meta.navigation} locale={meta.locale} />
                      )}
                    </Route>
                    {/* The form of a record whose key is "trash". */}
                    <Route path="/:resource/trash/edit">
                      {({ resource }) => (
                        <RecordPage key={location} editing slug={resource} recordKey="trash" items={meta.navigation} locale={meta.locale} />
                      )}
                    </Route>
                    <Route path="/:resource/trash/:key">
                      {({ resource }) => (
                        <TrashedPage key={location} slug={resource} recordKey={segment()} items={meta.navigation} locale={meta.locale} />
                      )}
                    </Route>
                    <Route path="/:resource/:key/edit">
                      {({ resource }) => (
                        <RecordPage key={location} editing slug={resource} recordKey={segment(1)} items={meta.navigation} locale={meta.locale} />
                      )}
                    </Route>
                    <Route>
                      <NotFound />
                    </Route>
                  </Switch>
                </Watching>
              </Suspense>
            </main>
          </div>
        </div>
        {Palette && <Palette open={palette} onClose={() => setPalette(false)} items={meta.navigation} locale={meta.locale} />}
        {ShortcutList && (
          <ShortcutList
            open={listing}
            onClose={() => setListing(false)}
            on={single}
            onSwitch={(on) => choose({ shortcuts: on ? 'on' : 'off' })}
            here={listed}
            notSaved={save.isError}
          />
        )}
        {Drawer && (
          <Drawer
            open={drawer}
            onClose={() => setDrawer(false)}
            // The new page takes focus itself.
            returnFocus={() => !navigated.current}
            button={menuButton}
            config={config}
            menu={{ ...menu, onNavigate: leave }}
          />
        )}
      </Notices>
      </Shortcuts>
    </Page>
  )
}

// Inside the provider, which the shell itself is above.
function ListKey({ onPress }: { onPress: () => void }) {
  useShortcut('?', onPress)

  return null
}
