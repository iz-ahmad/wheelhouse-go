import { LoaderCircleIcon, PencilIcon } from 'lucide-react'
import { type ComponentType, type KeyboardEvent, useLayoutEffect, useRef, useState } from 'react'
import { Link } from 'wouter'
import { type RecordDetail, useFormSchema, useRecord, useReread } from '../api/queries'
import type { components } from '../api/schema'
import type { CellEditorProps } from '../edit/CellEditor'
import { type Result, useEditField } from '../edit/useEditField'
import { visible } from '../form/conditions'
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
  /** Why this record's value isn't changed here. */
  const refusalOf = (of: RecordDetail | undefined, fields: Parameters<typeof visible>[0] | undefined) => {
    if (of?.can_update === false) return m('cantChangeRecord')
    if (!of || !fields) return undefined
    const values = Object.fromEntries(Object.entries(of.values).map(([key, input]) => [key, input.value]))

    return visible(fields, values).has(column.edits) ? undefined : m('fieldNotUsed')
  }
  const refusal = refusalOf(record.data, form.data?.fields)
  const label = m('editorFor', { column: column.label, name })
  const read = record.isFetching ? undefined : record.data

  if (open && refusal && read) setOpen(false)
  if (open && !held && read && !record.error && !refusal && field && Editor) setHeld(read)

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

  // A switch has no third position for not set.
  if (kind === 'boolean' && !column.blank) {
    return (
      <span {...reach}>
        <Switch
          editing={editing}
          column={column}
          recordKey={recordKey}
          label={label}
          value={value?.value ?? null}
          refusal={refusal}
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
      // Said here for a finger, which points at nothing before it presses.
      const no = failed ? undefined : refusalOf(first.data, second.data?.fields)
      if (no) notice(no, { asks: true })
      if (failed || no || !arrived) setOpen(false)
    })
  }
  const words = m('editCell', { column: column.label, name, value: inWords(column, value, locale) })
  // Locked, it stays the same element, so that the focus isn't lost with it.
  const mark = refusal ? null : open ? (
    <span aria-hidden="true" className={waiting}>
      <LoaderCircleIcon className={`${pencil} motion-safe:animate-spin`} />
    </span>
  ) : (
    <PencilIcon aria-hidden="true" className={`${pencil} ${shownOnUse}`} />
  )
  const edit = {
    ref: button,
    type: 'button' as const,
    'aria-label': words,
    'aria-busy': open || undefined,
    'aria-disabled': refusal ? true : undefined,
    'data-tip': refusal,
    onClick: refusal ? () => notice(refusal, { asks: true }) : start,
    // Moving on or Escape before it has opened is a change of mind.
    onBlur: () => setOpen(false),
    onKeyDown: (event: KeyboardEvent) => {
      if (event.key === 'Escape') setOpen(false)
    },
  }

  if (title) {
    return (
      <span {...reach} className="group/cell relative flex w-fit items-center gap-1">
        {title}
        <button
          {...edit}
          className="grid size-6 shrink-0 cursor-pointer place-items-center rounded-sm aria-disabled:cursor-default [@media(hover:hover)]:absolute [@media(hover:hover)]:inset-y-0 [@media(hover:hover)]:start-full [@media(hover:hover)]:my-auto"
        >
          {mark}
        </button>
      </span>
    )
  }

  const before = kind === 'number' || kind === 'decimal' || kind === 'money'
  // Where a pointer can hover, the pencil lies in the cell's padding, so that it
  // doesn't widen the column while it isn't seen.
  const beside = (
    <span
      className={`grid place-items-center [@media(hover:hover)]:absolute [@media(hover:hover)]:inset-y-0 ${before ? 'end-full [@media(hover:hover)]:me-0.5' : 'start-full [@media(hover:hover)]:ms-0.5'}`}
    >
      {mark}
    </span>
  )

  return (
    <span {...reach} className="block">
      <button {...edit} className={`group/cell flex min-h-6 w-full cursor-pointer items-center rounded-sm aria-disabled:cursor-default ${before ? 'justify-end' : 'text-start'}`}>
        <span className="relative flex min-w-0 items-center gap-1.5">
          {before && beside}
          {drawn}
          {!before && beside}
        </span>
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
  refusal: string | undefined
  onSaved: (value: string) => void
}

/** Saves at once, showing the new value until the server says otherwise. */
function Switch({ editing, column, recordKey, label, value, refusal, onSaved }: SwitchProps) {
  const { save, busy } = useEditField(editing.slug, recordKey)
  const [sending, setSending] = useState<string>()
  const notice = useNotice()
  const reread = useReread()
  const shown = sending ?? value

  const toggle = async () => {
    if (refusal) return notice(refusal, { asks: true })
    if (busy) return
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
    const elsewhere = result.kind === 'invalid' && result.elsewhere
    const link = elsewhere ? { href: `/${editing.slug}/${encodeURIComponent(recordKey)}/edit`, label: m('openForm') } : undefined
    notice(m('actionFailed', { action: label, message }), { asks: true, link })
  }

  return (
    <input
      type="checkbox"
      // oxlint-disable-next-line jsx-a11y/role-has-required-aria-props -- a checkbox says by itself whether it is on
      role="switch"
      aria-label={label}
      aria-disabled={refusal ? true : undefined}
      data-tip={refusal}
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
  if (column.kind === 'boolean') return m(cell.value === 'true' ? 'yes' : 'no')

  return column.kind === 'number' || column.kind === 'decimal' ? formatNumber(cell.value, locale, cell.currency) : cell.value
}
