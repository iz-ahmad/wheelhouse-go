import { Tabs } from '@base-ui/react/tabs'
import { type ReactNode, useId } from 'react'
import type { FormNode } from '../api/queries'
import { m } from '../messages'

interface Props {
  node: FormNode
  renderField: (name: string) => ReactNode
  /** Whether a field is on the page. */
  shown: (name: string) => boolean
  /** Whether a field has an error. */
  wrong: (name: string) => boolean
  /** The open tab of each set of tabs, by its path. */
  open: Record<string, number>
  onOpen: (path: string, tab: number) => void
  path?: string
  /** Whether a card is around it already. */
  carded?: boolean
}

const columns = ['', '', 'sm:grid-cols-2', 'sm:grid-cols-2 xl:grid-cols-3', 'sm:grid-cols-2 xl:grid-cols-4']
const card = 'card flex min-w-0 flex-col gap-5 p-5'

// A form holds fields, and a detail page columns, in the same places.
const leaf = (node: FormNode) => node.kind === 'field' || node.kind === 'column'
const nameOf = (node: FormNode) => node.field ?? node.column ?? ''

export const fieldsIn = (node: FormNode): string[] => (leaf(node) ? [nameOf(node)] : (node.children ?? []).flatMap(fieldsIn))

/** The tabs to open so that the field is on screen, by their paths. */
export function tabsHolding(node: FormNode, name: string, path = '0'): Record<string, number> | undefined {
  if (leaf(node)) {
    return nameOf(node) === name ? {} : undefined
  }
  for (const [index, child] of (node.children ?? []).entries()) {
    const inner = tabsHolding(child, name, `${path}.${index}`)
    if (inner) {
      return node.kind === 'tabs' ? { ...inner, [path]: index } : inner
    }
  }

  return undefined
}

export function Layout(props: Props) {
  const { node, path = '0', carded = false } = props
  const id = useId()
  const some = (names: string[]) => names.some(props.shown)
  const inside = (of: FormNode, at: string) =>
    (of.children ?? []).map((child, index) => <Layout {...props} key={index} node={child} path={`${at}.${index}`} carded />)
  // Neighboring fields share a card, and everything else brings its own. Each
  // child keeps its index, which tabs are named by.
  const cards = (of: FormNode, at: string, wanted: (child: FormNode) => boolean = () => true) => {
    const runs: { start: number; loose: boolean; children: number[] }[] = []
    for (const [index, child] of (of.children ?? []).entries()) {
      if (!wanted(child)) continue
      const loose = leaf(child) || child.kind === 'grid'
      const last = runs.at(-1)
      if (loose && last?.loose) last.children.push(index)
      else runs.push({ start: index, loose, children: [index] })
    }

    return runs.map((run) => {
      const items = run.children.map((index) => (
        <Layout {...props} key={index} node={of.children?.[index] as FormNode} path={`${at}.${index}`} carded={run.loose} />
      ))
      if (!run.loose) return items
      const names = run.children.flatMap((index) => fieldsIn(of.children?.[index] as FormNode))

      return some(names) ? (
        <div key={`card-${run.start}`} data-card className={card}>
          {items}
        </div>
      ) : null
    })
  }

  if (node.kind !== 'tabs' && !some(fieldsIn(node))) {
    return null
  }
  if (carded && leaf(node)) {
    return props.renderField(nameOf(node))
  }

  // A layout may be one field or one grid, with nothing around it to bring a card.
  if (!carded && (leaf(node) || node.kind === 'grid')) {
    return (
      <div data-card className={card}>
        <Layout {...props} carded />
      </div>
    )
  }

  switch (node.kind) {
    case 'grid':
      return <div className={`grid items-start gap-5 ${columns[node.columns ?? 1]}`}>{inside(node, path)}</div>
    case 'section':
      return (
        <section aria-labelledby={id} data-card={carded ? undefined : ''} className={carded ? 'flex min-w-0 flex-col gap-5' : card}>
          <h2 id={id} className={`border-b border-line font-semibold wrap-anywhere ${carded ? 'pb-2' : '-mx-5 -mt-5 px-5 py-3.5'}`}>
            {node.title}
          </h2>
          {inside(node, path)}
        </section>
      )
    case 'tabs':
      return (
        <Tabs.Root
          value={props.open[path] ?? 0}
          onValueChange={(tab: number) => props.onOpen(path, tab)}
          data-card={carded ? undefined : ''}
          className={carded ? 'flex min-w-0 flex-col' : 'card flex min-w-0 flex-col'}
        >
          <Tabs.List className={`relative flex gap-1 overflow-x-auto border-b border-line ${carded ? '' : 'px-3'}`}>
            {(node.children ?? []).map((tab, index) => (
              <Tabs.Tab
                key={index}
                value={index}
                className="flex min-h-11 shrink-0 cursor-pointer items-center gap-1.5 rounded-lg px-3 font-medium text-muted transition-colors hover:text-ink focus-visible:-outline-offset-2 data-active:text-ink"
              >
                {tab.title}
                {fieldsIn(tab).some((name) => props.shown(name) && props.wrong(name)) && (
                  <span className="text-xs font-semibold text-danger">{m('hasErrors')}</span>
                )}
              </Tabs.Tab>
            ))}
            <Tabs.Indicator data-tab-line="" className="tab-line" />
          </Tabs.List>
          {(node.children ?? []).map((tab, index) => (
            // Kept while closed, so that a half-typed value stays.
            <Tabs.Panel key={index} value={index} keepMounted className={`flex flex-col gap-5 ${carded ? 'pt-5' : 'p-5'}`}>
              {inside(tab, `${path}.${index}`)}
            </Tabs.Panel>
          ))}
        </Tabs.Root>
      )
    case 'side':
      return <div className="flex min-w-0 flex-col gap-5">{carded ? inside(node, path) : cards(node, path)}</div>
    default: {
      if (carded) {
        return <div className="flex min-w-0 flex-col gap-5">{inside(node, path)}</div>
      }
      const onSide = (child: FormNode) => child.kind === 'side'
      if (!node.children?.some(onSide)) {
        return <div className="flex min-w-0 flex-col gap-5">{cards(node, path)}</div>
      }

      return (
        <div className="grid items-start gap-5 lg:grid-cols-[minmax(0,1fr)_20rem]">
          <div className="flex min-w-0 flex-col gap-5">{cards(node, path, (child) => !onSide(child))}</div>
          <div className="flex min-w-0 flex-col gap-5">{cards(node, path, onSide)}</div>
        </div>
      )
    }
  }
}
