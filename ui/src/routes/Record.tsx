import { useQueryClient } from '@tanstack/react-query'
import { Trash2Icon } from 'lucide-react'
import { useEffect, useRef, useState } from 'react'
import { useLocation } from 'wouter'
import { ActionButtons } from '../actions/ActionButtons'
import { useAction } from '../actions/useAction'
import { ApiError } from '../api/client'
import { type NavigationItem, useCheck, useDelete, useFormSchema, useRecord, useResource, useSave } from '../api/queries'
import { browserStorage, removeDraft } from '../form/draft'
import { FormView, recordBase } from '../form/FormView'
import { ReadView } from '../form/ReadView'
import { m } from '../messages'
import { useCrumb, useDraftKey, useHeading, useStillHere } from '../shell/context'
import { useNotice } from '../shell/Notices'
import { useOnDemand } from '../shell/onDemand'
import { release } from '../shell/unsaved'
import { Button, buttonClass } from '../ui/Button'
import { PageSkeleton } from '../ui/Skeleton'
import { State } from '../ui/State'
import { NotFound } from './NotFound'

const loadConfirm = () => import('../ui/Confirm')

interface Props {
  slug: string
  recordKey: string
  items: NavigationItem[]
  locale: string
}

export default function RecordPage({ slug, recordKey, items, locale }: Props) {
  const [dirty, setDirty] = useState(false)
  const form = useFormSchema(slug)
  const record = useRecord(slug, recordKey, dirty)
  const save = useSave(slug, recordKey)
  const check = useCheck(slug, recordKey)
  const notice = useNotice()
  const here = useStillHere()
  const draftKey = useDraftKey(form.data?.drafts, slug, recordKey)
  const [, navigate] = useLocation()
  const queries = useQueryClient()
  const remove = useDelete(slug, recordKey)
  const [Confirm, fetchConfirm, askConfirm] = useOnDemand(loadConfirm)
  const resource = useResource(slug)
  const actions = useAction(slug, {
    unsaved: () => dirty,
    // By hand, since a changed form keeps the record from refetching.
    reread: async () => {
      const { data, error } = await record.refetch()
      if (error instanceof ApiError && error.status === 404) return 'gone'

      return data && !data.can_update ? 'locked' : undefined
    },
  })
  // Undefined until first asked for, so that closing can hand focus back.
  const [asking, setAsking] = useState<boolean>()
  const closed = useRef<() => void>(undefined)
  // Leaving the page takes the question with it.
  useEffect(() => () => closed.current?.(), [])

  const failure = record.error ?? form.error
  const status = failure instanceof ApiError ? failure.status : 0
  const label = items.find((item) => item.slug === slug)?.label ?? slug
  // Named only once its heading is on the page to take focus.
  const loaded = record.data && form.data ? record.data.title : undefined
  // What was typed, or an action still at work, keeps a vanished record's page up.
  const gone = status === 404 && !dirty && !actions.busy
  const title = gone ? undefined : status === 403 ? m('denied', { name: label }) : loaded
  const heading = useHeading(title)
  useCrumb(status === 403 ? undefined : title)

  if (gone) {
    return <NotFound />
  }
  if (status === 403) {
    return <State kind="denied" as="h1" headingRef={heading} title={title ?? ''} hint={m('deniedHint')} />
  }
  // What is on screen outlasts a server that can't answer for a while.
  if (!record.data || !form.data) {
    return failure ? (
      <State
        kind="error"
        title={m('recordFailed')}
        hint={failure.message}
        action={<Button onClick={() => void Promise.all([record.refetch(), form.refetch()])}>{m('retry')}</Button>}
      />
    ) : (
      <PageSkeleton />
    )
  }

  const { singular } = form.data
  const destroy = async () => {
    if (remove.isPending || remove.isSuccess) {
      return
    }
    try {
      await remove.mutateAsync()
    } catch {
      // The dialog shows why.
      return
    }
    const storage = browserStorage()
    if (draftKey && storage) removeDraft(storage, draftKey)
    if (here()) {
      // The question moves out before the list takes the page.
      await new Promise<void>((resolve) => {
        closed.current = resolve
        setAsking(false)
      })
    }
    // Someone who has moved on stays where they are.
    if (here()) {
      release()
      navigate(`/${slug}`)
    }
    notice(m('deleted', { name: singular }))
    queries.removeQueries({ queryKey: ['record', slug, recordKey] })
  }

  const offered = resource.data?.actions.filter((action) => record.data.actions.includes(action.name)) ?? []

  return (
    <div className="flex max-w-5xl flex-col gap-5">
      <div className="flex min-h-9 flex-wrap items-center gap-3">
        <h1 ref={heading} tabIndex={-1} className="title min-w-0 grow">
          {record.data.title}
        </h1>
        {/* On a phone, a title's length mustn't decide where two buttons sit. */}
        <div className={`flex flex-wrap items-center gap-3 ${offered.length > 0 ? 'max-sm:basis-full' : ''}`}>
          <ActionButtons
            actions={offered}
            busy={actions.busy}
            onPick={(action, from) => actions.start(action, { kind: 'record', key: recordKey, title: record.data.title }, () => from)}
          />
          {record.data.can_delete && (
            <button
              type="button"
              className={`${buttonClass()} text-danger`}
              onPointerEnter={() => void fetchConfirm()}
              onFocus={() => void fetchConfirm()}
              onClick={() => {
                remove.reset()
                setAsking(true)
                void askConfirm().then((arrived) => arrived || setAsking(undefined))
              }}
            >
              <Trash2Icon aria-hidden="true" className="size-4" />
              {m('delete')}
            </button>
          )}
        </div>
      </div>
      {form.data.fields.length === 0 ? (
        <State kind="empty" title={m('noForm')} />
      ) : record.data.can_update || dirty ? (
        <FormView
          slug={slug}
          draftKey={draftKey}
          form={form.data}
          record={record.data}
          listHref={`/${slug}`}
          locale={locale}
          check={check}
          onDirty={setDirty}
          save={async (values) => {
            const saved = await save.mutateAsync(values)
            notice(m('saved'))

            return recordBase(saved)
          }}
        />
      ) : (
        <ReadView form={form.data} record={record.data} locale={locale} />
      )}
      {actions.dialog}
      {asking !== undefined && Confirm && (
        <Confirm
          open={asking}
          title={m('deleteTitle', { name: record.data.title })}
          hint={m('deleteHint')}
          cancel={m('cancel')}
          confirm={m('delete')}
          danger
          busy={remove.isPending}
          failure={remove.error?.message}
          onCancel={() => setAsking(false)}
          onConfirm={() => void destroy()}
          onClosed={() => closed.current?.()}
        />
      )}
    </div>
  )
}
