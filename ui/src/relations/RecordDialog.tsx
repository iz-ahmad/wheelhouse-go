import { AlertDialog } from '@base-ui/react/alert-dialog'
import { useCallback, useId, useRef, useState } from 'react'
import { ApiError } from '../api/client'
import { useApi, useCheck, useCreate, useFormSchema, useRecord, useSave } from '../api/queries'
import type { Option } from '../form/fields/BelongsTo'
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
import { popup } from './popup'

interface Props {
  /** The related resource's. */
  slug: string
  /** Absent where the form says it. */
  singular?: string | undefined
  /** Absent while creating. */
  recordKey?: string | undefined
  /** The parent's relationship, as the API takes it. */
  via?: string | undefined
  /** Fields that name the parent. */
  fixed?: readonly string[] | undefined
  /** Given where a picker asks for the record, which it then picks. */
  onMade?: ((option: Option) => void) | undefined
  /** What a new record holds from the start: the parent's key. */
  given?: Values | undefined
  locale: string
  open: boolean
  returnTo: () => HTMLElement | null
  onClose: () => void
  /** Called once it has moved out. */
  onClosed: () => void
}

/** A related record's form, over the parent's page. */
export default function RecordDialog({ slug, singular: named, recordKey, via, fixed, given, onMade, locale, open, returnTo, onClose, onClosed }: Props) {
  const creating = recordKey === undefined
  const api = useApi()
  // A picker in this form may open another of these over it.
  const ids = useId()
  const arrived = useArrived()
  const notice = useNotice()
  const form = useFormSchema(slug)
  const singular = named ?? form.data?.singular ?? ''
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
        {/* A form's submit would reach the form this one is over. */}
        <AlertDialog.Popup finalFocus={() => returnTo() ?? true} className={popup} onSubmit={(event) => event.stopPropagation()}>
          <AlertDialog.Title className="text-base font-semibold wrap-anywhere">{title}</AlertDialog.Title>
          {ready && (creating || record.data?.can_update || held) ? (
            <div ref={first}>
              <FormView
                slug={slug}
                idPrefix={ids}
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
                once={onMade !== undefined}
                save={async (values, another) => {
                  if (creating) {
                    const { key } = await create.mutateAsync(values)
                    notice(m('created', { name: singular }))
                    if (onMade) {
                      // One the user can't read back is still picked.
                      const label = await api.get('/resources/{resource}/records/{key}', { params: { resource: slug, key } }).then(
                        (made) => made.title,
                        () => key,
                      )
                      onMade({ value: key, label })
                    }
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
