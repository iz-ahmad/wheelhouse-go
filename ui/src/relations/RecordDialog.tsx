import { AlertDialog } from '@base-ui/react/alert-dialog'
import { useCallback, useRef, useState } from 'react'
import { ApiError } from '../api/client'
import { useCheck, useCreate, useFormSchema, useRecord, useSave } from '../api/queries'
import { FormView, recordBase } from '../form/FormView'
import type { Values } from '../form/state'
import { initialValues } from '../form/values'
import { inSentence } from '../form/words'
import { m } from '../messages'
import { useDraftKey } from '../shell/context'
import { useNotice } from '../shell/Notices'
import { Button, buttonClass } from '../ui/Button'
import Confirm, { backdropClass } from '../ui/Confirm'
import { useArrived } from '../ui/motion'

interface Props {
  /** The related resource's. */
  slug: string
  singular: string
  /** Absent while creating. */
  recordKey?: string | undefined
  /** The parent's relationship, as the API takes it. */
  via: string
  /** Fields that name the parent. */
  fixed: readonly string[]
  /** What a new record holds from the start: the parent's key. */
  given?: Values | undefined
  locale: string
  open: boolean
  returnTo: () => HTMLElement | null
  onClose: () => void
  /** Called once it has moved out. */
  onClosed: () => void
}

const popup =
  'card pop fixed inset-x-4 top-10 z-30 mx-auto flex max-h-[calc(100dvh-5rem)] max-w-3xl flex-col gap-4 overflow-y-auto bg-page p-5 shadow-pop [--pop:var(--wh-slow)]'

/** A related record's form, over the parent's page. */
export default function RecordDialog({ slug, singular, recordKey, via, fixed, given, locale, open, returnTo, onClose, onClosed }: Props) {
  const creating = recordKey === undefined
  const arrived = useArrived()
  const notice = useNotice()
  const form = useFormSchema(slug)
  const dirty = useRef(false)
  const keep = useRef<() => boolean>(undefined)
  const [held, setHeld] = useState(false)
  // A changed form keeps the record from refetching under it.
  const record = useRecord(slug, recordKey ?? '', creating || held)
  const create = useCreate(slug, via)
  const save = useSave(slug, recordKey ?? '', via)
  const check = useCheck(slug, recordKey, via)
  const draftKey = useDraftKey(form.data?.drafts, slug, recordKey ?? null)
  const [asking, setAsking] = useState<{ kept: boolean; open: boolean }>()
  const onDirty = useCallback((now: boolean, store: () => boolean) => {
    dirty.current = now
    keep.current = store
    setHeld(now)
  }, [])
  // The form may arrive after the dialog has taken the focus.
  const first = useCallback((element: HTMLDivElement | null) => {
    element?.querySelector<HTMLElement>('input, select, textarea')?.focus()
  }, [])

  const close = () => {
    // It would be gone before the answer, which then has no form to reach.
    if (create.isPending || save.isPending) return
    if (!dirty.current) {
      onClose()

      return
    }
    setAsking({ kept: keep.current?.() ?? false, open: true })
  }

  const title = creating
    ? m('newOne', { name: inSentence(singular, locale) })
    : m('editOne', { name: record.data?.title ?? inSentence(singular, locale) })
  const failure = form.error ?? (creating ? null : record.error)
  const ready = form.data && (creating || record.data)

  return (
    <AlertDialog.Root open={arrived && open} onOpenChange={(next) => !next && close()} onOpenChangeComplete={(next) => !next && onClosed()}>
      <AlertDialog.Portal>
        <AlertDialog.Backdrop className={backdropClass} />
        <AlertDialog.Popup finalFocus={() => returnTo() ?? true} className={popup}>
          <AlertDialog.Title className="text-base font-semibold wrap-anywhere">{title}</AlertDialog.Title>
          {ready && (creating || record.data?.can_update || held) ? (
            <div ref={first}>
              <FormView
                slug={slug}
                idPrefix="d"
                draftKey={draftKey}
                form={form.data}
                record={record.data}
                fixed={fixed}
                given={given}
                listHref={`/${slug}`}
                locale={locale}
                check={check}
                onDirty={onDirty}
                onCancel={close}
                save={async (values, another) => {
                  if (creating) {
                    await create.mutateAsync(values)
                    notice(m('created', { name: singular }))
                    if (another) return { values: { ...initialValues(form.data.fields), ...given }, version: null }
                    onClose()

                    return undefined
                  }
                  const saved = await save.mutateAsync(values)
                  notice(m('saved'))
                  onClose()

                  return recordBase(saved)
                }}
              />
            </div>
          ) : (
            <>
              {failure ? (
                <p role="alert" className="text-danger wrap-anywhere">
                  {failure instanceof ApiError ? failure.message : m('loadFailed')}
                </p>
              ) : ready ? (
                <p className="text-muted">{m('cantChangeRecord')}</p>
              ) : (
                <output className="wait text-muted">{m('loading')}</output>
              )}
              <div className="flex flex-wrap justify-end gap-2">
                <button type="button" className={buttonClass()} onClick={onClose}>
                  {m('cancel')}
                </button>
                {failure && <Button onClick={() => void Promise.all([form.refetch(), ...(creating ? [] : [record.refetch()])])}>{m('retry')}</Button>}
              </div>
            </>
          )}
          {asking && (
            <Confirm
              open={asking.open}
              title={m('closeTitle')}
              hint={m(asking.kept ? 'leaveKept' : 'leaveHint')}
              cancel={m('keepEditing')}
              confirm={m('close')}
              onCancel={() => setAsking({ ...asking, open: false })}
              onConfirm={() => {
                setAsking({ ...asking, open: false })
                onClose()
              }}
              onClosed={() => setAsking(undefined)}
            />
          )}
        </AlertDialog.Popup>
      </AlertDialog.Portal>
    </AlertDialog.Root>
  )
}
