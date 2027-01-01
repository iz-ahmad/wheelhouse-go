import { AlertDialog } from '@base-ui/react/alert-dialog'
import { useState } from 'react'
import { ApiError } from '../api/client'
import { type FormSchema, type OptionSource, useAttach, useDetach, useEditLink, useLinkValues } from '../api/queries'
import type { components } from '../api/schema'
import { changes } from '../form/draft'
import { FormView } from '../form/FormView'
import type { Values } from '../form/state'
import { inSentence } from '../form/words'
import { m } from '../messages'
import { useNotice } from '../shell/Notices'
import { Button, buttonClass } from '../ui/Button'
import Confirm, { backdropClass } from '../ui/Confirm'
import { useArrived } from '../ui/motion'
import { popup } from './popup'

type Table = components['schemas']['ApiTable']

export interface Parent {
  resource: string
  key: string
  relation: string
}

interface Props {
  parent: Parent
  table: Table
  /** The linked record whose join row changes, or is removed. Absent while attaching. */
  related?: { key: string; title: string } | undefined
  detaching?: boolean | undefined
  locale: string
  open: boolean
  returnTo: () => HTMLElement | null
  onClose: () => void
  onClosed: () => void
}

// No column can be named with a leading underscore.
const chosen = '_keys'

const picker = (label: string): FormSchema['fields'][number] => ({
  name: chosen,
  label,
  kind: 'belongs_to_many',
  help: '',
  placeholder: '',
  required: true,
  read_only: false,
  only_on_create: false,
  blank: false,
  blank_on_new: false,
})

/** Attaches records to a parent, changes what a link holds, or removes one. */
export default function AttachDialog(props: Props) {
  return props.detaching ? <Detach {...props} /> : <Link {...props} />
}

function Detach({ parent, related, open, returnTo, onClose, onClosed }: Props) {
  const detach = useDetach(parent)
  const notice = useNotice()
  const title = related?.title ?? ''

  return (
    <Confirm
      open={open}
      title={m('detachTitle', { name: title })}
      hint={m('detachHint')}
      cancel={m('cancel')}
      confirm={m('detach')}
      danger
      busy={detach.isPending}
      failure={detach.error?.message}
      returnTo={returnTo}
      onCancel={onClose}
      onConfirm={() => {
        if (detach.isPending || detach.isSuccess || !related) return
        void detach.mutateAsync([related.key]).then(
          () => {
            onClose()
            notice(m('detached', { name: title }))
          },
          // The dialog shows why.
          () => {},
        )
      }}
      onClosed={onClosed}
    />
  )
}

function Link({ parent, table, related, locale, open, returnTo, onClose, onClosed }: Props) {
  const arrived = useArrived()
  const notice = useNotice()
  const attach = useAttach(parent)
  const edit = useEditLink(parent, related?.key ?? '')
  const held = useLinkValues(parent, related?.key)
  const [asking, setAsking] = useState<boolean>()
  const [dirty, setDirty] = useState(false)
  const join = table.pivot_form
  const form: FormSchema = related
    ? join
    : {
        singular: table.singular,
        drafts: false,
        fields: [picker(table.label), ...join.fields],
        layout: { kind: 'stack', children: [{ kind: 'field', field: chosen }, ...(join.layout.children ?? [])] },
      }
  const values: Values | undefined = held.data && Object.fromEntries(Object.entries(held.data.values).map(([name, input]) => [name, input.value]))
  const source: OptionSource = { link: parent }
  const together = join.fields.flatMap((field) => (field.currency_input ? [[field.name, field.currency_input]] : []))
  const close = () => {
    if (attach.isPending || edit.isPending) return
    if (dirty) setAsking(true)
    else onClose()
  }
  const title = related
    ? m('editLinkTitle', { name: related.title })
    : m('attachOne', { name: inSentence(table.label, locale) })

  return (
    <AlertDialog.Root open={arrived && open} onOpenChange={(next) => !next && close()} onOpenChangeComplete={(next) => !next && onClosed()}>
      <AlertDialog.Portal>
        <AlertDialog.Backdrop className={backdropClass} />
        <AlertDialog.Popup finalFocus={() => returnTo() ?? true} className={popup} onSubmit={(event) => event.stopPropagation()}>
          <AlertDialog.Title className="text-base font-semibold wrap-anywhere">{title}</AlertDialog.Title>
          {!related || values ? (
            <FormView
              slug={table.slug}
              idPrefix="l"
              form={form}
              given={values}
              stored={held.data?.values}
              listHref=""
              locale={locale}
              sourceOf={(name) => (name === chosen ? source : undefined)}
              submitLabel={related ? m('save') : m('attach')}
              once
              check={() => Promise.resolve()}
              onDirty={setDirty}
              onCancel={close}
              save={async ({ [chosen]: keys, ...sent }) => {
                if (related) {
                  // What wasn't changed here keeps what it holds by now. A join
                  // row's form has no lists.
                  const typed = Object.entries(sent).flatMap(([name, value]) => (Array.isArray(value) ? [] : [[name, value] as const]))
                  await edit.mutateAsync(changes(values ?? {}, Object.fromEntries(typed), together).values)
                  notice(m('saved'))
                } else {
                  if (!Array.isArray(keys) || keys.length === 0) {
                    throw new ApiError(422, m('chooseRecords'), { [chosen]: [m('chooseRecords')] })
                  }
                  await attach.mutateAsync({ keys, values: sent })
                  notice(m('attached'))
                }
                onClose()

                return undefined
              }}
            />
          ) : (
            <>
              {held.error ? (
                <p role="alert" className="text-danger wrap-anywhere">
                  {held.error.message}
                </p>
              ) : (
                <output className="wait text-muted">{m('loading')}</output>
              )}
              <div className="flex flex-wrap justify-end gap-2">
                <button type="button" className={buttonClass()} onClick={onClose}>
                  {m('cancel')}
                </button>
                {held.error && <Button onClick={() => void held.refetch()}>{m('retry')}</Button>}
              </div>
            </>
          )}
          {asking !== undefined && (
            <Confirm
              open={asking}
              title={m('closeTitle')}
              hint={m('leaveHint')}
              cancel={m('keepEditing')}
              confirm={m('close')}
              onCancel={() => setAsking(false)}
              onConfirm={() => {
                setAsking(false)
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
