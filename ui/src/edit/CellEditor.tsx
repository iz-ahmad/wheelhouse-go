import { LoaderCircleIcon } from 'lucide-react'
import { type FocusEvent, type KeyboardEvent, type Ref, useCallback, useEffect, useEffectEvent, useId, useImperativeHandle, useRef, useState } from 'react'
import { Link } from 'wouter'
import type { FormField, RecordDetail } from '../api/queries'
import { Control, helpOf } from '../form/Field'
import type { Option } from '../form/fields/BelongsTo'
import { inWords } from '../form/ReadValue'
import { inputNames, sameValue, type Values } from '../form/state'
import { m } from '../messages'
import { useNotice } from '../shell/Notices'
import { useUnsaved } from '../shell/unsaved'
import { Button } from '../ui/Button'
import { type Result, useEditField } from './useEditField'

export interface CellEditorProps {
  slug: string
  field: FormField
  /** As it was read for this edit: what the person sees first. */
  record: RecordDetail
  locale: string
  /** What the input is called. */
  label: string
  /** What a notice calls it, where the label doesn't say whose it is. */
  what?: string
  /** With what the server answered, or nothing when there was nothing to send. */
  onClose: (result: Result | undefined) => void
  /** Saved only when asked to, with buttons that ask. A list's cell saves on leaving. */
  explicit?: boolean
  ref?: Ref<EditorHandle>
}

export interface EditorHandle {
  /** Saves what was changed and closes. Answers false when the editor stays. */
  finish: () => Promise<boolean>
}

type Refusal = Exclude<Result, { kind: 'saved' }>

const inputsOf = (values: RecordDetail['values'], names: string[]): Values =>
  Object.fromEntries(names.map((name) => [name, values[name]?.value ?? null]))

/** Takes the focus as it opens, which only the reader does. */
export default function CellEditor({ slug, field, record, locale, label, what = label, onClose, explicit = false, ref }: CellEditorProps) {
  const id = useId()
  const names = inputNames(field)
  const [seen] = useState(() => inputsOf(record.values, names))
  const [values, setValues] = useState(seen)
  const [answer, setAnswer] = useState<Result>()
  const [picked, setPicked] = useState<Option>()
  const { save, busy } = useEditField(slug, record.key)
  const box = useRef<HTMLDivElement>(null)
  const notice = useNotice()
  const here = useRef(true)
  const toForm = useRef(false)
  // Beside the state: a page on its way in hides this one, and hidden state waits.
  const refused = useRef<Refusal>(undefined)
  const sent = useRef<Values>(undefined)
  // Arrows step through a closed select: only a choice made otherwise saves.
  const stepping = useRef(false)
  // Removing a focused input says it lost the focus.
  const closed = useRef(false)
  const differ = (a: Values, b: Values) => names.some((name) => !sameValue(a[name], b[name]))
  const saving = useRef(false)
  const onItsWay = useCallback(() => saving.current, [])
  // Typed and not saved is asked about on leaving, and outlasts an ended session.
  const letGo = useUnsaved(differ(values, seen), undefined, undefined, onItsWay)
  // A toggle that can be left unset is a select too.
  const chosen = field.kind === 'select' || field.kind === 'toggle'
  const input = () => box.current?.querySelector<HTMLElement>('input, select, textarea, [role=combobox]')

  const close = (result: Result | undefined) => {
    closed.current = true
    onClose(result)
  }

  // Asked again while a save is on its way, save answers with that one.
  const send = async (next: Values, was: Values): Promise<boolean> => {
    if (closed.current) return true
    if (!differ(next, was)) {
      close(answer?.kind === 'moved' ? answer : undefined)

      return true
    }
    sent.current = next
    refused.current = undefined
    setAnswer(undefined)
    saving.current = true
    const answered = await save(field, next, was)
    saving.current = false
    if (answered.kind === 'saved') {
      if (!closed.current) close(answered)

      return true
    }
    refused.current = answered
    if (here.current) setAnswer(answered)
    else tell(answered)

    return false
  }

  const tell = (result: Refusal) => {
    const message = result.kind === 'moved' ? m('movedNow', { value: inWords(field, result.values, locale) }) : result.message
    notice(m('editNotSaved', { what, message }), { asks: true })
  }
  useImperativeHandle(ref, () => ({ finish: () => send(values, seen) }))
  // The row or the page can go while the refusal shows, which takes it along.
  const gone = useEffectEvent(() => {
    here.current = false
    if (!closed.current && !toForm.current && refused.current) tell(refused.current)
  })
  useEffect(() => {
    here.current = true

    return () => gone()
  }, [])

  const arrive = useEffectEvent(() => {
    const control = input()
    if (!control) return
    control.focus()
    // Focus alone leaves a partly hidden input where it is.
    control.scrollIntoView({ block: 'nearest', inline: 'nearest' })
    if (control instanceof HTMLInputElement) return control.select()
    // A long text is added to more often than it is replaced.
    if (control instanceof HTMLTextAreaElement) return control.setSelectionRange(control.value.length, control.value.length)
    if (!(control instanceof HTMLSelectElement)) return
    try {
      control.showPicker()
    } catch {
      // Not every browser opens it from here.
    }
  })
  useEffect(() => arrive(), [])

  const change = (name: string, value: string) => {
    if (busy) return
    const next = { ...values, [name]: value === '' ? null : value }
    setValues(next)
    if (answer?.kind !== 'moved') {
      refused.current = undefined
      setAnswer(undefined)
    }
    if (chosen && !explicit && !stepping.current) void send(next, seen)
  }

  const keys = (event: KeyboardEvent) => {
    // A picker's list is elsewhere on the page, and its keys are its own.
    if (!box.current?.contains(event.target as Node)) return
    // A select's open picker is inside the editor, and Escape closes only that. A list's cell has nothing typed to lose.
    if (explicit && event.key === 'Escape' && event.target instanceof HTMLOptionElement) return
    // In a long text Enter starts a line, and saving takes Control or Command.
    const control =
      event.target instanceof HTMLInputElement ||
      event.target instanceof HTMLSelectElement ||
      (event.target instanceof HTMLTextAreaElement && (event.ctrlKey || event.metaKey))
    if (event.key === 'Escape') {
      event.preventDefault()
      event.stopPropagation()
      if (!busy) close(answer?.kind === 'moved' ? answer : undefined)
    } else if (event.key === 'Enter' && control) {
      event.preventDefault()
      void send(values, seen)
      // In an open picker the keys are an option's, and move without choosing.
    } else if (event.target instanceof HTMLSelectElement && (event.key.startsWith('Arrow') || event.key.length === 1)) {
      stepping.current = true
    }
  }

  // Leaving with something changed saves it. A value already refused waits for Enter.
  const leave = (event: FocusEvent) => {
    // Another window taking over leaves the input focused.
    if (closed.current || busy || box.current?.contains(event.relatedTarget) || document.activeElement === event.target) return
    if (!differ(values, seen)) return close(answer?.kind === 'moved' ? answer : undefined)
    if (sent.current && !differ(values, sent.current)) return
    void send(values, seen)
  }

  const theirs = answer?.kind === 'moved' ? inputsOf(answer.values, names) : undefined
  const told = answer?.kind === 'moved' ? inWords(field, answer.values, locale) : undefined
  const wrong = answer?.kind === 'invalid' && !answer.elsewhere ? [answer.message] : undefined
  // A list's header says what its column is, and it edits no time.
  const help = explicit ? helpOf(field) : ''

  return (
    // oxlint-disable-next-line jsx-a11y/no-static-element-interactions -- the keys and the focus are the input's inside
    <div
      ref={box}
      onBlur={explicit ? undefined : leave}
      onKeyDown={keys}
      onPointerDown={() => (stepping.current = false)}
      aria-busy={busy}
      className="flex flex-col gap-1.5 rounded-lg bg-card whitespace-normal"
    >
      {/* Scrolled into view with room for the focus ring, however a browser rounds. */}
      <div className="relative [&_:is(input,select,textarea)]:scroll-mx-1">
        {/* A relationship's button is named by what stands here. */}
        {field.kind === 'belongs_to' && (
          <span id={`${id}-label`} className="sr-only">
            {label}
          </span>
        )}
        <Control
          field={field}
          id={id}
          values={values}
          label={label}
          readOnly={busy}
          describedBy={[help && `${id}-help`, answer && `${id}-answer`].filter(Boolean).join(' ') || undefined}
          errorOf={(name) => (name === field.name ? wrong : undefined)}
          onChange={change}
          onLeave={() => {}}
          creating={false}
          slug={slug}
          related={picked ?? record.values[field.name]}
          onPick={(option) => {
            if (option) setPicked(option)
            change(field.name, option?.value ?? '')
          }}
        />
        {busy && (
          <span className={`pointer-events-none absolute inset-y-0 grid place-items-center [animation:wh-wait_0s_300ms_backwards] ${chosen ? 'end-8' : 'end-2.5'}`}>
            <LoaderCircleIcon aria-hidden="true" className="size-4 text-muted motion-safe:animate-spin" />
          </span>
        )}
      </div>
      {help && (
        <p id={`${id}-help`} className="text-[0.8125rem] text-muted wrap-anywhere">
          {help}
        </p>
      )}
      {explicit && answer?.kind !== 'moved' && (
        <div className="flex flex-wrap gap-2">
          <Button variant="primary" aria-disabled={busy || undefined} onClick={() => void send(values, seen)}>
            {m('save')}
          </Button>
          <Button variant="quiet" aria-disabled={busy || undefined} onClick={() => !busy && close(undefined)}>
            {m('cancel')}
          </Button>
        </div>
      )}
      {answer && answer.kind !== 'saved' && (
        // Pressing here leaves the focus in the input, which would save on leaving.
        // oxlint-disable-next-line jsx-a11y/no-noninteractive-element-interactions
        <div id={`${id}-answer`} role="alert" onMouseDown={(event) => event.preventDefault()} className="card flex flex-col items-start gap-2 p-2.5 text-[0.8125rem] wrap-anywhere">
          {theirs && told !== undefined ? (
            <>
              <p>{m('movedNow', { value: told })}</p>
              <div className="flex flex-wrap gap-2">
                <Button
                  onClick={() => {
                    // The buttons go away while it saves.
                    input()?.focus()
                    void send(values, theirs)
                  }}
                >
                  {m('useMine')}
                </Button>
                <Button
                  variant="quiet"
                  onClick={() => {
                    input()?.focus()
                    close(answer)
                  }}
                >
                  {/* A button doesn't wrap, and the whole value is written above it. */}
                  {told.length > 40 ? m('useTheirs') : m('keepThat', { value: told })}
                </Button>
              </div>
            </>
          ) : (
            answer.kind !== 'moved' && (
              <>
                <p className="text-danger">{answer.message}</p>
                {/* The change is made there instead, which needs no question. */}
                {answer.kind === 'invalid' && answer.elsewhere && (
                  <Link
                    onClick={() => {
                      toForm.current = true
                      letGo()
                    }}
                    href={`/${slug}/${encodeURIComponent(record.key)}/edit`} className="rounded-sm font-medium underline underline-offset-2">
                    {m('openForm')}
                  </Link>
                )}
              </>
            )
          )}
        </div>
      )}
    </div>
  )
}
