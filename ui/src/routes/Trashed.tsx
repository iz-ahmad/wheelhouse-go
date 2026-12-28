import { useQueryClient } from '@tanstack/react-query'
import { RotateCcwIcon, Trash2Icon } from 'lucide-react'
import { useEffect, useRef, useState } from 'react'
import { useLocation } from 'wouter'
import { useBringBack } from '../actions/useTrash'
import { ApiError } from '../api/client'
import {
  type NavigationItem,
  type RecordDetail,
  useDetail,
  useForceDelete,
  useFormSchema,
  useResource,
  useTrashed,
} from '../api/queries'
import type { components } from '../api/schema'
import { Layout } from '../form/Layout'
import { ReadView } from '../form/ReadView'
import { Cell } from '../list/Cell'
import { formatDateTime } from '../list/format'
import { m } from '../messages'
import { useCrumb, useHeading, useStillHere } from '../shell/context'
import { useNotice } from '../shell/Notices'
import { useOnDemand } from '../shell/onDemand'
import { Button, buttonClass } from '../ui/Button'
import { Row } from './Detail'
import { NotFound } from './NotFound'
import { Unshown } from './RecordHeading'

const loadConfirm = () => import('../ui/Confirm')

interface Props {
  slug: string
  recordKey: string
  items: NavigationItem[]
  locale: string
}

/** A record in the trash: read, restored or deleted for good, and never changed. */
export default function TrashedPage({ slug, recordKey, items, locale }: Props) {
  const resource = useResource(slug)
  // Kept on screen once restored or deleted, while the page is left.
  const [leaving, setLeaving] = useState(false)
  const record = useTrashed(slug, recordKey, leaving)
  const detailed = resource.data?.detail === true
  const detail = useDetail(slug, detailed)
  const form = useFormSchema(slug)

  const failure = record.error ?? resource.error ?? form.error ?? (detailed ? detail.error : null)
  const status = failure instanceof ApiError ? failure.status : 0
  const label = items.find((item) => item.slug === slug)?.label ?? slug
  const ready = record.data && form.data && resource.data && (!detailed || detail.data)
  const gone = status === 404 && !leaving
  const title = gone ? undefined : status === 403 ? m('denied', { name: label }) : ready ? record.data?.title : undefined
  const heading = useHeading(title)
  useCrumb(status === 403 ? undefined : title)

  if (gone) {
    return <NotFound />
  }
  if (status === 403 || !record.data || !form.data || !resource.data || (detailed && !detail.data)) {
    return (
      <Unshown
        status={status}
        heading={heading}
        title={title ?? ''}
        failure={failure}
        onRetry={() => void Promise.all([record.refetch(), resource.refetch(), form.refetch(), detail.refetch()])}
      />
    )
  }

  return (
    <div className="flex max-w-5xl flex-col gap-5">
      <h1 ref={heading} tabIndex={-1} className="title min-h-9">
        {record.data.title}
      </h1>
      <Bar slug={slug} recordKey={recordKey} record={record.data} locale={locale} canView={resource.data.can_view} onLeaving={setLeaving} />
      {detailed && detail.data ? (
        <Read layout={detail.data.layout} columns={detail.data.columns} record={record.data} locale={locale} now={new Date(record.dataUpdatedAt)} />
      ) : (
        <ReadView form={form.data} record={record.data} locale={locale} />
      )}
    </div>
  )
}

interface BarProps {
  slug: string
  recordKey: string
  record: RecordDetail
  locale: string
  canView: boolean
  /** Holds the page as it is while it is left. */
  onLeaving: (leaving: boolean) => void
}

/** Since when the record is in the trash, and the ways out of it. */
function Bar({ slug, recordKey, record, locale, canView, onLeaving }: BarProps) {
  const [, navigate] = useLocation()
  const here = useStillHere()
  const notice = useNotice()
  const queries = useQueryClient()
  const bringBack = useBringBack(slug)
  const purge = useForceDelete(slug, recordKey)
  const [Confirm, fetchConfirm, askConfirm] = useOnDemand(loadConfirm)
  // Undefined until first asked for, so that closing can hand focus back.
  const [asking, setAsking] = useState<boolean>()
  const [busy, setBusy] = useState(false)
  const closed = useRef<() => void>(undefined)
  useEffect(() => () => closed.current?.(), [])
  const list = `/${slug}?tab=trash`

  const restore = async () => {
    if (busy) return
    setBusy(true)
    onLeaving(true)
    await bringBack(recordKey, record.title, (outcome) => {
      // Someone who has moved on stays where they are.
      if (outcome === 'failed' || !here()) {
        onLeaving(false)

        return
      }
      navigate(outcome === 'back' && canView ? `/${slug}/${encodeURIComponent(recordKey)}` : list, { replace: true })
    })
    setBusy(false)
  }

  const destroy = async () => {
    if (purge.isPending || purge.isSuccess) return
    onLeaving(true)
    try {
      await purge.mutateAsync()
    } catch {
      // The dialog shows why.
      onLeaving(false)

      return
    }
    if (here()) {
      // The question moves out before the list takes the page.
      await new Promise<void>((resolve) => {
        closed.current = resolve
        setAsking(false)
      })
    }
    if (here()) navigate(list, { replace: true })
    notice(m('forceDeleted', { name: record.title }))
    queries.removeQueries({ queryKey: ['trashed', slug, recordKey] })
  }

  const failure = purge.error instanceof ApiError && purge.error.status === 404 ? m('goneFromTrash', { name: record.title }) : purge.error?.message

  return (
    <div className="card flex flex-wrap items-center gap-3 px-4 py-3">
      <p className="grow">{record.deleted_at && m('inTrashSince', { when: formatDateTime(record.deleted_at, locale) })}</p>
      {record.can_restore && (
        <Button aria-disabled={busy || undefined} onClick={() => void restore()}>
          <RotateCcwIcon aria-hidden="true" className="size-4" />
          {m('restore')}
        </Button>
      )}
      {record.can_force_delete && (
        <button
          type="button"
          className={`${buttonClass()} text-danger`}
          onPointerEnter={() => void fetchConfirm()}
          onFocus={() => void fetchConfirm()}
          onClick={() => {
            purge.reset()
            setAsking(true)
            void askConfirm().then((arrived) => arrived || setAsking(undefined))
          }}
        >
          <Trash2Icon aria-hidden="true" className="size-4" />
          {m('forceDelete')}
        </button>
      )}
      {asking !== undefined && Confirm && (
        <Confirm
          open={asking}
          title={m('forceDeleteTitle', { name: record.title })}
          hint={m('deleteHint')}
          cancel={m('cancel')}
          confirm={m('forceDelete')}
          danger
          busy={purge.isPending}
          failure={failure}
          onCancel={() => setAsking(false)}
          onConfirm={() => void destroy()}
          onClosed={() => closed.current?.()}
        />
      )}
    </div>
  )
}

interface ReadProps {
  layout: components['schemas']['ApiDetail']['layout']
  columns: components['schemas']['ApiColumn'][]
  record: RecordDetail
  locale: string
  now: Date
}

/** The page a record is read on, with nothing to change it by. */
function Read({ layout, columns, record, locale, now }: ReadProps) {
  const [open, setOpen] = useState<Record<string, number>>({})

  return (
    <Layout
      node={layout}
      renderField={(name) => {
        const column = columns.find((one) => one.name === name)

        return column ? (
          <Row
            key={name}
            column={column}
            value={<Cell column={column} cell={record.cells?.[name]} locale={locale} now={now} wrap />}
            onEdit={undefined}
            editor={undefined}
            onClose={() => {}}
          />
        ) : null
      }}
      shown={() => true}
      wrong={() => false}
      open={open}
      onOpen={(path, tab) => setOpen((chosen) => ({ ...chosen, [path]: tab }))}
    />
  )
}
