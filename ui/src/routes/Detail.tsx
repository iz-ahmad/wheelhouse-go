import { PencilIcon } from 'lucide-react'
import { type ComponentType, lazy, type ReactNode, type Ref, Suspense, useLayoutEffect, useRef, useState } from 'react'
import { Link } from 'wouter'
import { useAction } from '../actions/useAction'
import { ApiError } from '../api/client'
import { type NavigationItem, useDetail, useFormSchema, useRecord, useReread, useResource } from '../api/queries'
import type { components } from '../api/schema'
import type { CellEditorProps, EditorHandle } from '../edit/CellEditor'
import type { Result } from '../edit/useEditField'
import { visible } from '../form/conditions'
import { browserStorage, readDraft } from '../form/draft'
import { Layout } from '../form/Layout'
import { Cell } from '../list/Cell'
import { m } from '../messages'
import { useCrumb, useDraftKey, useHeading } from '../shell/context'
import { useOnDemand } from '../shell/onDemand'
import { useShortcut } from '../shell/shortcuts'
import { isUnsaved } from '../shell/unsaved'
import { buttonClass } from '../ui/Button'
import { NotFound } from './NotFound'
import { lookIn, RecordHeading, Unshown } from './RecordHeading'

const RelationTables = lazy(() => import('../relations/RelationTables'))
const loadEditor = () => import('../edit/CellEditor')

interface Props {
  slug: string
  recordKey: string
  items: NavigationItem[]
  locale: string
}

/** The page a record is read on, where one value at a time can be changed. */
export default function DetailPage({ slug, recordKey, items, locale }: Props) {
  const detail = useDetail(slug)
  const resource = useResource(slug)
  const form = useFormSchema(slug)
  const record = useRecord(slug, recordKey, false)
  const reread = useReread()
  const actions = useAction(slug, {
    unsaved: isUnsaved,
    reread: async () => {
      const { error } = await record.refetch()

      return error instanceof ApiError && error.status === 404 ? 'gone' : undefined
    },
  })
  const [Editor, , askEditor] = useOnDemand(loadEditor)
  // The column whose value is being changed.
  const [editing, setEditing] = useState<string>()
  const editor = useRef<EditorHandle>(null)
  const [tabs, setTabs] = useState<Record<string, number>>({})
  const draftKey = useDraftKey(form.data?.drafts, slug, recordKey)

  const failure = record.error ?? detail.error ?? form.error
  const status = failure instanceof ApiError ? failure.status : 0
  const label = items.find((item) => item.slug === slug)?.label ?? slug
  const loaded = record.data && detail.data && form.data ? record.data.title : undefined
  // An open editor holds what was typed, so the page stays under it, and saving says what is wrong.
  const held = editing !== undefined
  // An action still at work keeps a vanished record's page up too.
  const gone = status === 404 && !actions.busy && !held
  const denied = status === 403 && !held
  const title = gone ? undefined : denied ? m('denied', { name: label }) : loaded
  const heading = useHeading(title)
  useCrumb(denied ? undefined : title)

  const editLink = useRef<HTMLAnchorElement>(null)
  const editable = !gone && !denied && detail.data !== undefined && record.data?.can_update === true && (form.data?.fields.length ?? 0) > 0
  const editKey = useShortcut('e', () => editLink.current?.click(), editable)

  if (gone) {
    return <NotFound trash={lookIn(resource.data)} />
  }
  // What is on screen outlasts a server that can't answer for a while.
  if (denied || !record.data || !detail.data || !form.data) {
    return (
      <Unshown
        status={status}
        heading={heading}
        title={title ?? ''}
        failure={failure}
        onRetry={() => void Promise.all([record.refetch(), detail.refetch(), form.refetch()])}
      />
    )
  }

  const { values, cells, can_update: mayChange } = record.data
  const { fields } = form.data
  const used = visible(fields, Object.fromEntries(Object.entries(values).map(([name, input]) => [name, input.value])))
  const now = new Date(record.dataUpdatedAt)
  const formHref = `/${slug}/${encodeURIComponent(recordKey)}/edit`

  // One editor at a time: what was typed in the open one is saved first, and a
  // value that is refused keeps it open.
  const edit = async (name: string) => {
    if (editing !== undefined && editor.current && !(await editor.current.finish())) return
    setEditing(name)
    void askEditor().then((arrived) => arrived || setEditing(undefined))
  }

  const row = (name: string) => {
    const column = detail.data.columns.find((one) => one.name === name)
    if (!column) return null
    const field = fields.find((one) => one.name === column.edits)

    return (
      <Row
        key={name}
        column={column}
        value={<Cell column={column} cell={cells?.[name]} locale={locale} now={now} wrap />}
        onEdit={mayChange && field && used.has(field.name) ? () => void edit(name) : undefined}
        editor={
          editing === name && field && Editor
            ? {
                Editor,
                props: { slug, field, record: record.data, locale, label: column.label, what: m('editorFor', { column: column.label, name: record.data.title }) },
                handle: editor,
              }
            : undefined
        }
        onClose={(result) => {
          setEditing((current) => (current === name ? undefined : current))
          if (result?.kind === 'moved') reread()
        }}
      />
    )
  }

  return (
    <div className="flex max-w-5xl flex-col gap-5">
      <RecordHeading
        slug={slug}
        recordKey={recordKey}
        record={record.data}
        singular={detail.data.singular}
        draftKey={draftKey}
        heading={heading}
        actions={actions}
      >
        {mayChange && fields.length > 0 && (
          <Link ref={editLink} href={formHref} aria-keyshortcuts={editKey} className={buttonClass()}>
            <PencilIcon aria-hidden="true" className="size-4" />
            {m('edit')}
          </Link>
        )}
      </RecordHeading>
      {draftKey !== undefined && mayChange && <Drafted draftKey={draftKey} href={formHref} />}
      <Layout
        node={detail.data.layout}
        renderField={row}
        shown={() => true}
        wrong={() => false}
        open={tabs}
        onOpen={(path, tab) => setTabs((chosen) => ({ ...chosen, [path]: tab }))}
      />
      {(resource.data?.tables.length ?? 0) > 0 && (
        <Suspense>
          <RelationTables key={`${slug}/${recordKey}`} slug={slug} recordKey={recordKey} locale={locale} />
        </Suspense>
      )}
    </div>
  )
}

/** Says that something typed into the form wasn't saved. */
function Drafted({ draftKey, href }: { draftKey: string; href: string }) {
  // As it was when the page opened: only the form writes drafts.
  const [drafted] = useState(() => {
    const storage = browserStorage()

    return storage !== undefined && readDraft(storage, draftKey, new Date()) !== null
  })

  return (
    drafted && (
      <p className="card flex flex-wrap items-center gap-2 px-4 py-3">
        {m('unsavedDraft')}
        <Link href={href} className="rounded-sm font-medium underline underline-offset-2">
          {m('openForm')}
        </Link>
      </p>
    )
  )
}

interface RowProps {
  column: components['schemas']['ApiColumn']
  value: ReactNode
  /** Undefined where the value can't be changed. */
  onEdit: (() => void) | undefined
  /** Stands in the value's place while it is changed. */
  editor:
    | {
        Editor: ComponentType<CellEditorProps>
        props: Omit<CellEditorProps, 'onClose' | 'explicit' | 'ref'>
        handle: Ref<EditorHandle>
      }
    | undefined
  onClose: (result: Result | undefined) => void
}

export function Row({ column, value, onEdit, editor, onClose }: RowProps) {
  const box = useRef<HTMLElement>(null)
  const pencil = useRef<HTMLButtonElement>(null)
  const back = useRef(false)
  const open = editor !== undefined

  useLayoutEffect(() => {
    if (open || !back.current) return
    back.current = false
    pencil.current?.focus()
  }, [open])

  const close = (result: Result | undefined) => {
    // Closed from inside, the focus returns to the pencil. A press on a button
    // leaves it nowhere in some browsers.
    back.current = document.activeElement === document.body || (box.current?.contains(document.activeElement) ?? false)
    onClose(result)
  }

  return (
    <dl className="flex min-w-0 flex-col gap-1">
      <dt className="text-[0.8125rem] font-medium text-muted wrap-anywhere">{column.label}</dt>
      <dd ref={box} className="flex min-h-8 items-start gap-2">
        {editor ? (
          <div className="min-w-0 grow">
            <editor.Editor ref={editor.handle} explicit {...editor.props} onClose={close} />
          </div>
        ) : (
          <>
            <div className="min-w-0 grow self-center wrap-anywhere">{value}</div>
            {onEdit && (
              <button
                ref={pencil}
                type="button"
                aria-label={m('editColumn', { column: column.label })}
                onClick={onEdit}
                className="grid size-8 shrink-0 cursor-pointer place-items-center rounded-lg text-muted transition-colors hover:bg-sunken hover:text-ink"
              >
                <PencilIcon aria-hidden="true" className="size-3.5" />
              </button>
            )}
          </>
        )}
      </dd>
    </dl>
  )
}
