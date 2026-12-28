import { LoaderCircleIcon, PencilIcon } from 'lucide-react'
import { type ComponentType, useLayoutEffect, useRef, useState } from 'react'
import { Link } from 'wouter'
import { type RecordDetail, useFormSchema, useRecord, useReread } from '../api/queries'
import type { components } from '../api/schema'
import type { CellEditorProps } from '../edit/CellEditor'
import { type Result, useEditField } from '../edit/useEditField'
import { m } from '../messages'
import { useNotice } from '../shell/Notices'
import { Cell } from './Cell'
import { formatNumber } from './format'

type Column = components['schemas']['ApiColumn']
type Value = components['schemas']['ApiCell']

/** What editing a list's cells needs from the list. */
export interface Editing {
  slug: string
  /** When the rows were read, which tells one reading from the next. */
  readAt: number
  /** The editor, once its script is here. */
  Editor: ComponentType<CellEditorProps> | undefined
  ask: () => Promise<boolean>
  onSaved: (record: RecordDetail) => void
}

interface Props {
  editing: Editing
  column: Column
  recordKey: string
  /** How the row names its record. */
  name: string
  cell: Value | undefined
  locale: string
  now: Date
  /** The editor of a column near the end grows toward the start. */
  end: boolean
  /** Where the record is, for a title that also leads there. */
  href: string | undefined
}

const waiting = '[animation:wh-wait_0s_300ms_backwards]'
const pencil = 'size-3.5 shrink-0 text-muted'
// Shown where it is pointed at or focused, and always where nothing can hover.
const shownOnUse = 'opacity-0 group-hover/cell:opacity-100 group-focus-visible/cell:opacity-100 [@media(hover:none)]:opacity-100'

/** A list's cell whose value can be changed where it is. */
export function EditCell({ editing, column, recordKey, name, cell, locale, now, end, href }: Props) {
  const { slug, readAt, Editor } = editing
  // Read only while the cell is pointed at, focused or open.
  const [wanted, setWanted] = useState(false)
  const [open, setOpen] = useState(false)
  // The record as the editor opened with it, which later readings don't replace.
  const [held, setHeld] = useState<RecordDetail>()
  // What was saved here, shown until the list is read again.
  const [saved, setSaved] = useState<{ readAt: number; cell: Value }>()
  const record = useRecord(slug, recordKey, !wanted)
  const form = useFormSchema(slug, wanted)
  const notice = useNotice()
  const reread = useReread()
  const box = useRef<HTMLDivElement>(null)
  const button = useRef<HTMLButtonElement>(null)
  const back = useRef(false)

  const field = form.data?.fields.find((one) => one.name === column.edits)
  const value = saved?.readAt === readAt ? saved.cell : cell
  const locked = record.data?.can_update === false
  const label = m('editorFor', { column: column.label, name })
  const read = record.isFetching ? undefined : record.data

  if (open && locked && read) setOpen(false)
  if (open && !held && read && !record.error && !locked && field && Editor) setHeld(read)

  useLayoutEffect(() => {
    if (open || !back.current) return
    back.current = false
    button.current?.focus()
  }, [open])

  const kind = column.kind
  const drawn = <Cell column={column} cell={value} locale={locale} now={now} />
  const title = href !== undefined && (
    <Link href={href} className="block w-fit rounded-sm font-medium underline-offset-2 hover:underline">
      {value?.value ? drawn : recordKey}
    </Link>
  )
  const reach = {
    onPointerEnter: () => setWanted(true),
    onFocus: () => setWanted(true),
    onPointerLeave: () => {
      if (!open) setWanted(false)
    },
    onBlur: () => {
      if (!open) setWanted(false)
    },
  }

  const done = (result: Result | undefined) => {
    // Closed from inside, the focus returns to the cell. Left, it stays where it went.
    back.current = box.current?.contains(document.activeElement) ?? false
    setOpen(false)
    setHeld(undefined)
    setWanted(false)
    if (result?.kind === 'moved') reread()
    if (result?.kind !== 'saved') return
    const next = result.record.values[column.edits]?.value ?? null
    const said = field?.options?.find((option) => option.value === next)?.label
    setSaved({ readAt, cell: { value: next, ...(said !== undefined && { label: said }) } })
    editing.onSaved(result.record)
  }

  if (kind === 'boolean') {
    return (
      <span {...reach}>
        <Switch
          editing={editing}
          column={column}
          recordKey={recordKey}
          label={label}
          value={value?.value ?? null}
          locked={locked}
          onSaved={(next) => setSaved({ readAt, cell: { value: next } })}
        />
      </span>
    )
  }

  if (held && field && Editor) {
    return (
      <div ref={box} className="grid">
        <div aria-hidden="true" className="invisible col-start-1 row-start-1">
          {drawn}
        </div>
        {/* As wide as the column at least, without making the column wider. */}
        <div className={`col-start-1 row-start-1 flex [contain:inline-size] ${end ? 'justify-end' : 'justify-start'}`}>
          <div className="relative z-3 -my-1.5 w-[max(100%,12rem)] shrink-0 text-start">
            <Editor slug={slug} field={field} record={held} locale={locale} label={label} onClose={done} />
          </div>
        </div>
      </div>
    )
  }

  const start = () => {
    setWanted(true)
    setOpen(true)
    // What was read before may be old by now.
    const reading = record.refetch({ cancelRefetch: false })
    const schema = form.data ? Promise.resolve(form) : form.refetch({ cancelRefetch: false })
    void Promise.all([reading, schema, editing.ask()]).then(([first, second, arrived]) => {
      const failed = first.error ?? second.error
      if (failed) notice(failed.message, { asks: true })
      if (failed || !arrived) setOpen(false)
    })
  }
  const words = m('editCell', { column: column.label, name, value: inWords(column, value, locale) })
  // Locked, it stays the same element, so that the focus isn't lost with it.
  const mark = locked ? null : open ? (
    <span aria-hidden="true" className={waiting}>
      <LoaderCircleIcon className={`${pencil} animate-spin`} />
    </span>
  ) : (
    <PencilIcon aria-hidden="true" className={`${pencil} ${shownOnUse}`} />
  )
  const edit = {
    ref: button,
    type: 'button' as const,
    'aria-label': words,
    'aria-busy': open || undefined,
    'aria-disabled': locked || undefined,
    'data-tip': locked ? m('cantChangeRecord') : undefined,
    onClick: locked ? undefined : start,
    // Moving on before it has opened is a change of mind.
    onBlur: () => setOpen(false),
  }

  if (title) {
    return (
      <span {...reach} className="group/cell flex items-center gap-1">
        {title}
        <button {...edit} className="grid size-6 shrink-0 cursor-pointer place-items-center rounded-sm aria-disabled:cursor-default">
          {mark}
        </button>
      </span>
    )
  }

  const before = kind === 'number' || kind === 'decimal' || kind === 'money'

  return (
    <span {...reach} className="block">
      <button {...edit} className={`group/cell flex min-h-6 w-full cursor-pointer items-center gap-1.5 rounded-sm aria-disabled:cursor-default ${before ? 'justify-end' : 'text-start'}`}>
        {before && mark}
        {drawn}
        {!before && mark}
      </button>
    </span>
  )
}

interface SwitchProps {
  editing: Editing
  column: Column
  recordKey: string
  label: string
  value: string | null
  locked: boolean
  onSaved: (value: string) => void
}

/** Saves at once, showing the new value until the server says otherwise. */
function Switch({ editing, column, recordKey, label, value, locked, onSaved }: SwitchProps) {
  const { save, busy } = useEditField(editing.slug, recordKey)
  const [sending, setSending] = useState<string>()
  const notice = useNotice()
  const reread = useReread()
  const shown = sending ?? value

  const toggle = async () => {
    if (busy || locked) return
    const name = column.edits
    const next = shown === 'true' ? 'false' : 'true'
    setSending(next)
    const result = await save({ name }, { [name]: next }, { [name]: shown })
    setSending(undefined)
    if (result.kind === 'saved') {
      onSaved(next)
      editing.onSaved(result.record)

      return
    }
    let message: string
    if (result.kind === 'moved') {
      reread()
      message = m('movedNow', { value: m(result.values[name]?.value === 'true' ? 'yes' : 'no') })
    } else {
      message = result.message
    }
    notice(m('actionFailed', { action: label, message }), { asks: true })
  }

  return (
    <input
      type="checkbox"
      // oxlint-disable-next-line jsx-a11y/role-has-required-aria-props -- a checkbox says by itself whether it is on
      role="switch"
      aria-label={label}
      aria-disabled={locked || undefined}
      data-tip={locked ? m('cantChangeRecord') : undefined}
      className="switch align-middle aria-disabled:cursor-default aria-disabled:opacity-50"
      checked={shown === 'true'}
      onChange={() => void toggle()}
    />
  )
}

/** The value as the cell writes it. */
function inWords(column: Column, cell: Value | undefined, locale: string): string {
  if (cell?.label) return cell.label
  if (!cell?.value) return m('empty')

  return column.kind === 'number' || column.kind === 'decimal' ? formatNumber(cell.value, locale, cell.currency) : cell.value
}
