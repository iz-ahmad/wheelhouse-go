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
}

const columns = ['', '', 'sm:grid-cols-2', 'sm:grid-cols-2 xl:grid-cols-3', 'sm:grid-cols-2 xl:grid-cols-4']
const card = 'rounded-md border border-line p-4'

export const fieldsIn = (node: FormNode): string[] =>
  node.kind === 'field' ? [node.field ?? ''] : (node.children ?? []).flatMap(fieldsIn)

/** The tabs to open so that the field is on screen, by their paths. */
export function tabsHolding(node: FormNode, name: string, path = '0'): Record<string, number> | undefined {
  if (node.kind === 'field') {
    return node.field === name ? {} : undefined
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
  const { node, path = '0' } = props
  const id = useId()
  const children = (of: FormNode, at: string) =>
    (of.children ?? []).map((child, index) => <Layout {...props} key={index} node={child} path={`${at}.${index}`} />)

  if (node.kind === 'field') {
    return props.shown(node.field ?? '') ? props.renderField(node.field ?? '') : null
  }
  if (node.kind !== 'tabs' && !fieldsIn(node).some(props.shown)) {
    return null
  }

  switch (node.kind) {
    case 'grid':
      return <div className={`grid items-start gap-4 ${columns[node.columns ?? 1]}`}>{children(node, path)}</div>
    case 'section':
      return (
        <section aria-labelledby={id} className={`flex flex-col gap-4 ${card}`}>
          <h2 id={id} className="font-semibold wrap-anywhere">
            {node.title}
          </h2>
          {children(node, path)}
        </section>
      )
    case 'tabs':
      return (
        <Tabs.Root value={props.open[path] ?? 0} onValueChange={(tab: number) => props.onOpen(path, tab)} className="flex flex-col gap-4">
          <Tabs.List className="flex gap-1 overflow-x-auto border-b border-line">
            {(node.children ?? []).map((tab, index) => (
              <Tabs.Tab
                key={index}
                value={index}
                className="-mb-px flex min-h-9 shrink-0 cursor-pointer items-center gap-1.5 border-b-2 border-transparent px-3 font-medium text-muted data-active:border-accent data-active:text-ink"
              >
                {tab.title}
                {fieldsIn(tab).some((name) => props.shown(name) && props.wrong(name)) && (
                  <span className="text-xs font-semibold text-danger">{m('hasErrors')}</span>
                )}
              </Tabs.Tab>
            ))}
          </Tabs.List>
          {(node.children ?? []).map((tab, index) => (
            // Kept while closed, so that a half-typed value stays.
            <Tabs.Panel key={index} value={index} keepMounted className="flex flex-col gap-4">
              {children(tab, `${path}.${index}`)}
            </Tabs.Panel>
          ))}
        </Tabs.Root>
      )
    case 'side':
      return <div className={`flex flex-col gap-4 ${card}`}>{children(node, path)}</div>
    default: {
      const side = (node.children ?? []).findIndex((child) => child.kind === 'side')
      if (side < 0) {
        return <div className="flex flex-col gap-4">{children(node, path)}</div>
      }
      // Each keeps its index, which tabs are named by.
      const items = children(node, path)

      return (
        <div className="grid items-start gap-4 lg:grid-cols-[minmax(0,1fr)_18rem]">
          <div className="flex min-w-0 flex-col gap-4">{items.filter((_, index) => node.children?.[index]?.kind !== 'side')}</div>
          <div className="flex min-w-0 flex-col gap-4">{items.filter((_, index) => node.children?.[index]?.kind === 'side')}</div>
        </div>
      )
    }
  }
}
