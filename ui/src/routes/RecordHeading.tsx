import { useQueryClient } from '@tanstack/react-query'
import { Trash2Icon } from 'lucide-react'
import { type ReactNode, type Ref, useEffect, useRef, useState } from 'react'
import { useLocation } from 'wouter'
import { ActionButtons } from '../actions/ActionButtons'
import type { useAction } from '../actions/useAction'
import { deleteQuestion, useDeletedNotice } from '../actions/useTrash'
import { type RecordDetail, useDelete, useResource } from '../api/queries'
import type { components } from '../api/schema'
import { browserStorage, removeDraft } from '../form/draft'
import { m } from '../messages'
import { useStillHere } from '../shell/context'
import { useOnDemand } from '../shell/onDemand'
import { release } from '../shell/unsaved'
import { Button, buttonClass } from '../ui/Button'
import { PageSkeleton } from '../ui/Skeleton'
import { State } from '../ui/State'

const loadConfirm = () => import('../ui/Confirm')

type Resource = components['schemas']['ApiResource']

interface Props {
  slug: string
  recordKey: string
  record: RecordDetail
  singular: string
  draftKey: string | undefined
  heading: Ref<HTMLHeadingElement>
  /** The page runs them, since a run at work keeps its page up. */
  actions: ReturnType<typeof useAction>
  /** Stands before the record's actions. */
  children?: ReactNode
}

/** The trash of a resource, for who sees it: where a record that isn't found may be. */
export function lookIn(resource: Resource | undefined): string | undefined {
  return resource?.trash && resource.tabs.some((tab) => tab.name === 'trash') ? `/${resource.slug}?tab=trash` : undefined
}

/** A record's title, with what can be done to it. */
export function RecordHeading({ slug, recordKey, record, singular, draftKey, heading, actions, children }: Props) {
  const here = useStillHere()
  const [, navigate] = useLocation()
  const queries = useQueryClient()
  const remove = useDelete(slug, recordKey)
  const resource = useResource(slug)
  const trash = resource.data?.trash ?? false
  const deleted = useDeletedNotice(slug, singular)
  const [Confirm, fetchConfirm, askConfirm] = useOnDemand(loadConfirm)
  // Undefined until first asked for, so that closing can hand focus back.
  const [asking, setAsking] = useState<boolean>()
  const closed = useRef<() => void>(undefined)
  // Leaving the page takes the question with it.
  useEffect(() => () => closed.current?.(), [])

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
    deleted(recordKey, record.title, trash, record.can_restore ?? false)
    queries.removeQueries({ queryKey: ['record', slug, recordKey] })
  }

  const offered = resource.data?.actions.filter((action) => record.actions.includes(action.name)) ?? []

  return (
    <>
      <div className="flex min-h-9 flex-wrap items-center gap-3">
        <h1 ref={heading} tabIndex={-1} className="title min-w-0 grow">
          {record.title}
        </h1>
        {/* On a phone, a title's length mustn't decide where two buttons sit. */}
        <div className={`flex flex-wrap items-center gap-3 ${offered.length > 0 ? 'max-sm:basis-full' : ''}`}>
          {children}
          <ActionButtons
            actions={offered}
            busy={actions.busy}
            onPick={(action, from) => actions.start(action, { kind: 'record', key: recordKey, title: record.title }, () => from)}
          />
          {record.can_delete && (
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
      {actions.dialog}
      {asking !== undefined && Confirm && (
        <Confirm
          open={asking}
          {...deleteQuestion(record.title, trash, record.can_restore ?? false)}
          cancel={m('cancel')}
          danger
          busy={remove.isPending}
          failure={remove.error?.message}
          onCancel={() => setAsking(false)}
          onConfirm={() => void destroy()}
          onClosed={() => closed.current?.()}
        />
      )}
    </>
  )
}

interface UnshownProps {
  status: number
  /** The heading and title of a page that is refused. */
  heading: Ref<HTMLHeadingElement>
  title: string
  failure: Error | null
  onRetry: () => void
}

/** What stands where a record can't be shown, or can't be shown yet. */
export function Unshown({ status, heading, title, failure, onRetry }: UnshownProps) {
  if (status === 403) {
    return <State kind="denied" as="h1" headingRef={heading} title={title} hint={m('deniedHint')} />
  }

  return failure ? (
    <State kind="error" title={m('recordFailed')} hint={failure.message} action={<Button onClick={onRetry}>{m('retry')}</Button>} />
  ) : (
    <PageSkeleton />
  )
}
