import { LoaderCircleIcon } from 'lucide-react'
import { type FormEvent, useEffect, useReducer, useRef, useState } from 'react'
import { Link } from 'wouter'
import { ApiError } from '../api/client'
import type { components } from '../api/schema'
import type { FormField, FormSchema, OptionSource, RecordDetail } from '../api/queries'
import { m } from '../messages'
import { useNotice } from '../shell/Notices'
import { useOnDemand } from '../shell/onDemand'
import { useSaveKey } from '../shell/shortcuts'
import { useUnsaved } from '../shell/unsaved'
import { buttonClass } from '../ui/Button'
import { useLast } from '../ui/motion'
import { visible } from './conditions'
import { DraftOffer } from './DraftOffer'
import { Field } from './Field'
import type { Option } from './fields/BelongsTo'
import { Layout, tabsHolding } from './Layout'
import { asList, listOf } from './list'
import { merge } from './merge'
import { ReadRow } from './ReadRow'
import { ReadValue } from './ReadValue'
import { useDraft } from './useDraft'
import { changes } from './draft'
import { inputNames, isDirty, payload, reduce, sameValue, start, type Sent, type Values } from './state'
import { initialValues } from './values'

export interface Base {
  values: Values
  version: string | null
}

const loadConflict = () => import('./Conflict')

/** A save refused because the record changed, waiting for the reader to choose. */
interface Clash {
  theirs: Base
  /** Mine on top of theirs, which is what "Keep mine" takes. */
  mine: Values
  names: string[]
  restoring: boolean
  values: { mine: RecordDetail['values']; theirs: RecordDetail['values'] }
}

export const recordBase = (record: RecordDetail): Base => ({
  values: Object.fromEntries(Object.entries(record.values).map(([name, input]) => [name, input.values ? asList(input.values) : input.value])),
  version: record.version,
})

interface Props {
  slug: string
  form: FormSchema
  /** Undefined while creating. */
  record?: RecordDetail
  /** What is stored, where the form changes something that isn't a record. */
  stored?: RecordDetail['values'] | undefined
  /** Where Cancel leads while creating, unless the form closes instead. */
  listHref: string
  locale: string
  check: (values: Sent, name: string, signal: AbortSignal) => Promise<void>
  /** Answers with what the form holds next, or nothing when the page moves on. */
  save: (values: Sent, another: boolean) => Promise<Base | undefined>
  /** keep stores a draft of what is typed, and answers whether there now is one. */
  onDirty?: (dirty: boolean, keep: () => boolean) => void
  /** Where what is typed is kept, or undefined to keep nothing. */
  draftKey?: string | undefined
  /** Given where the form is in a dialog, which this closes. */
  onCancel?: () => void
  /** Offers no second record after the first. */
  once?: boolean
  /** In place of "Create" or "Save". */
  submitLabel?: string
  /** Where a field's picker gets its records, if not from the form's resource. */
  sourceOf?: (name: string) => OptionSource | undefined
  /** Fields the server fills in, which the form neither shows nor sends. */
  fixed?: readonly string[]
  /** What a new record holds from the start, for its conditions to read. */
  given?: Values | undefined
  /** Tells this form's ids from another's on the same page. */
  idPrefix?: string
}

export function FormView({ slug, form, record, stored, listHref, locale, check, save, onDirty, draftKey, onCancel, once, submitLabel, sourceOf, fixed = [], given, idPrefix = 'f' }: Props) {
  const creating = record === undefined && stored === undefined
  const mode = creating ? 'create' : 'update'
  const [state, dispatch] = useReducer(reduce, undefined, () => {
    const base = record ? recordBase(record) : { values: { ...initialValues(form.fields), ...given }, version: null }

    return start(base.values, base.version)
  })
  const [seen, setSeen] = useState(record?.version)
  const [busy, setBusy] = useState(false)
  const [failure, setFailure] = useState<string>()
  const [refused, setRefused] = useState(false)
  const [open, setOpen] = useState<Record<string, number>>({})
  const [target, setTarget] = useState<{ id: string }>()
  const [round, setRound] = useState(0)
  const running = useRef(false)
  const checked = useRef<Values>(state.base)
  const checking = useRef<{ name: string; controller: AbortController }>(undefined)
  const [picked, setPicked] = useState<Record<string, Option>>({})
  // The names of records in many-to-many fields, by field and key.
  const [names, setNames] = useState<Record<string, Record<string, string>>>({})
  const [clash, setClash] = useState<Clash>()
  const [Conflict, fetchConflict] = useOnDemand(loadConflict)
  const notice = useNotice()
  const dirty = isDirty(state)
  const together = form.fields.flatMap((field) => (field.currency_input ? [[field.name, field.currency_input]] : []))
  const lists = form.fields.filter((field) => field.kind === 'belongs_to_many').map((field) => field.name)
  // A list too long to show is changed in its table.
  const tooLong = lists.filter((name) => record?.values[name]?.over)
  const unsent = [...fixed, ...tooLong]
  const labelOf = (name: string, key: string) =>
    names[name]?.[key] ?? record?.values[name]?.options?.find((option) => option.value === key)?.label ?? key
  const chosenIn = (values: Values, name: string): Option[] => listOf(values[name]).map((key) => ({ value: key, label: labelOf(name, key) }))

  const draft = useDraft({
    draftKey,
    state,
    together,
    // A field's name has no colon, so one marks a key of a list.
    labels: (values) =>
      Object.fromEntries([
        ...Object.entries(picked).flatMap(([name, option]) => (values[name] === option.value ? [[name, option.label]] : [])),
        ...lists.flatMap((name) => chosenIn(values, name).map((option) => [`${name}:${option.value}`, option.label])),
      ]),
  })

  useUnsaved(dirty, draft.keep)
  useEffect(() => onDirty?.(dirty, draft.keep), [dirty, onDirty, draft.keep])
  const element = useRef<HTMLFormElement>(null)
  useSaveKey(() => element.current?.requestSubmit())

  // A clean form follows the record. A changed one takes what doesn't collide,
  // such as what an action changed, and otherwise finds out when it saves.
  if (record && record.version !== seen) {
    setSeen(record.version)
    const theirs = recordBase(record)
    if (!isDirty(state)) {
      dispatch({ type: 'saved', ...theirs })
    } else if (!busy) {
      const merged = merge(state.base, state.values, theirs.values, together)
      if (merged.conflicts.length === 0) {
        dispatch({ type: 'merged', theirs, values: merged.values })
      }
    }
  }

  useEffect(() => {
    if (target) {
      document.getElementById(target.id)?.focus()
    }
  }, [target])

  const shown = visible(form.fields, state.values)
  for (const name of fixed) shown.delete(name)
  const editable = (field: FormField) => !field.read_only && (creating || !field.only_on_create) && !unsent.includes(field.name)
  const holder = (name: string) => form.fields.find((field) => inputNames(field).includes(name))
  const idOf = (name: string) => {
    const field = holder(name)

    return field?.currency_input === name ? `${idPrefix}-${field.name}-currency` : `${idPrefix}-${name}`
  }
  const goTo = (name: string) => {
    const field = holder(name)
    if (field) {
      setOpen((now) => ({ ...now, ...tabsHolding(form.layout, field.name) }))
      setTarget({ id: idOf(name) })
    }
  }

  const change = (name: string, value: string) => {
    // What a save sends is what the form shows when it answers.
    if (running.current) {
      return
    }
    if (checking.current?.name === name) {
      checking.current.controller.abort()
    }
    dispatch({ type: 'change', name, value })
  }

  const leave = (name: string) => {
    const value = state.values[name] ?? null
    if (sameValue(value, checked.current[name])) {
      return
    }
    checked.current = { ...checked.current, [name]: value }
    checking.current?.controller.abort()
    const controller = new AbortController()
    checking.current = { name, controller }
    check(payload(state, form.fields, mode, unsent), name, controller.signal).then(
      () => dispatch({ type: 'checked', names: [name], errors: {} }),
      (error: unknown) => {
        // Saving is what counts, so a check that couldn't run says nothing.
        const messages = error instanceof ApiError && error.status === 422 ? error.errors[name] : undefined
        if (messages && !controller.signal.aborted) {
          dispatch({ type: 'checked', names: [name], errors: { [name]: messages } })
        }
      },
    )
  }

  const relatedTo = (name: string) => {
    const chosen = picked[name]

    return chosen && chosen.value === state.values[name] ? chosen : record?.values[name]
  }

  // Takes what the record holds now, with what I changed on top.
  const rebase = (theirs: Base, values: Values) => {
    checked.current = theirs.values
    setRefused(false)
    dispatch({ type: 'merged', theirs, values })
  }

  // Puts what I changed since base on top of theirs, and asks about what both did.
  const bring = (base: Values, mine: Values, theirs: Base, values: Clash['values'], restoring: boolean) => {
    const merged = merge(base, mine, theirs.values, together)
    const onPage = visible(form.fields, merged.values)
    const clashing = merged.conflicts.filter((name) => onPage.has(holder(name)?.name ?? ''))
    if (clashing.length === 0) {
      rebase(theirs, merged.values)
      if (restoring) {
        draft.taken()
      } else {
        const labels = [...new Set(merged.taken.flatMap((name) => holder(name)?.label ?? []))]
        notice(labels.length === 0 ? m('mergedSame') : m('mergedChanged', { fields: labels.join(', ') }), { asks: true })
      }

      return
    }
    setClash({ theirs, mine: merged.values, names: clashing, values, restoring })
    void fetchConflict().then((arrived) => arrived || setFailure(m('conflictUnavailable')))
  }

  const shownAs = (values: Values, label: (name: string) => string | undefined): RecordDetail['values'] =>
    Object.fromEntries(
      Object.entries(values).map(([name, value]) => [
        name,
        lists.includes(name)
          ? { value: null, values: listOf(value), options: chosenIn(values, name) }
          : { value, label: label(name) ?? '' },
      ]),
    )

  const resolve = (current: RecordDetail) => {
    const mine = shownAs(state.values, (name) => relatedTo(name)?.label)
    bring(state.base, state.values, recordBase(current), { mine, theirs: current.values }, false)
  }

  const restore = () => {
    const kept = draft.offered
    if (!kept || running.current) return
    // A draft typed somewhere else doesn't say what the server fills in here.
    const inputs = new Set(form.fields.flatMap(inputNames).filter((name) => !fixed.includes(name)))
    const known = (values: Values) => Object.fromEntries(Object.entries(values).filter(([name]) => inputs.has(name)))
    // What was typed since the page opened stays.
    const typed = changes(state.base, state.values, together).values
    const mine = { ...state.base, ...known(kept.values), ...typed }
    const labels = kept.labels ?? {}
    const single = Object.entries(labels).filter(([name]) => !name.includes(':'))
    setPicked((now) => ({
      ...Object.fromEntries(single.map(([name, label]) => [name, { value: mine[name] ?? '', label }])),
      ...now,
    }))
    setNames((now) => {
      const next = { ...now }
      for (const [marked, label] of Object.entries(labels)) {
        const [name = '', key] = marked.split(/:(.*)/)
        if (key !== undefined) next[name] = { [key]: label, ...next[name] }
      }

      return next
    })
    bring(
      { ...state.base, ...known(kept.base) },
      mine,
      { values: state.base, version: state.version },
      { mine: shownAs(mine, (name) => labels[name]), theirs: record?.values ?? shownAs(state.base, () => undefined) },
      true,
    )
  }

  const submit = async (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault()
    if (running.current) {
      return
    }
    running.current = true
    setBusy(true)
    setFailure(undefined)
    notice(undefined)
    checking.current?.controller.abort()
    const another = (event.nativeEvent as SubmitEvent).submitter?.getAttribute('name') === 'another'

    try {
      const next = await save(payload(state, form.fields, mode, unsent), another)
      draft.forget()
      if (next) {
        setRefused(false)
        dispatch({ type: 'saved', ...next })
        checked.current = next.values
        if (another) {
          // Fresh inputs, on the first tab, with the first field ready.
          setRound((now) => now + 1)
          setOpen({})
          const first = form.fields.find(editable)
          if (first) {
            setTarget({ id: idOf(first.name) })
          }
        }
      }
    } catch (error) {
      if (error instanceof ApiError && error.status === 409) {
        resolve((error.body as components['schemas']['ApiConflict']).current)

        return
      }
      if (error instanceof ApiError && error.status === 404 && !creating) {
        setFailure(m('deletedElsewhere'))

        return
      }
      const errors = error instanceof ApiError && error.status === 422 ? error.errors : {}
      if (Object.keys(errors).length === 0) {
        setFailure(error instanceof Error ? error.message : String(error))

        return
      }
      setRefused(true)
      dispatch({ type: 'errors', errors })
      const first = form.fields.filter((field) => shown.has(field.name)).flatMap(inputNames).find((name) => errors[name])
      if (first) {
        goTo(first)
      } else {
        setTarget({ id: `${idPrefix}-errors` })
      }
    } finally {
      running.current = false
      setBusy(false)
    }
  }

  // In reading order, then those no field on the page takes.
  const listed = form.fields.filter((field) => shown.has(field.name)).flatMap(inputNames)
  const problems = [
    ...listed.filter((name) => state.errors[name]).map((name) => ({ name, linked: true })),
    ...Object.keys(state.errors)
      .filter((name) => !listed.includes(name))
      .map((name) => ({ name, linked: false })),
  ]

  const row = (name: string) => {
    const field = form.fields.find((one) => one.name === name)
    if (!field) {
      return null
    }
    if (!editable(field)) {
      return <ReadRow key={name} field={field} values={record?.values ?? stored ?? {}} locale={locale} />
    }

    return (
      <Field
        key={name}
        field={field}
        id={`${idPrefix}-${name}`}
        values={state.values}
        creating={creating}
        slug={slug}
        related={relatedTo(name)}
        onPick={(option) => {
          if (option) {
            setPicked((now) => ({ ...now, [name]: option }))
          }
          change(name, option?.value ?? '')
        }}
        chosen={field.kind === 'belongs_to_many' ? chosenIn(state.values, name) : undefined}
        onPickMany={(options) => {
          setNames((now) => ({ ...now, [name]: { ...now[name], ...Object.fromEntries(options.map((one) => [one.value, one.label])) } }))
          change(name, asList(options.map((one) => one.value)) ?? '')
        }}
        locale={locale}
        source={sourceOf?.(name)}
        errorOf={(input) => state.errors[input]}
        onChange={change}
        onLeave={leave}
      />
    )
  }

  const settle = (values: Values) => {
    if (clash) {
      rebase(clash.theirs, values)
      if (clash.restoring) draft.taken()
      setClash(undefined)
    }
  }
  // Kept while the question moves out.
  const asked = useLast(clash)
  const clashes = asked
    ? form.fields
        .filter((field) => inputNames(field).some((name) => asked.names.includes(name)))
        .map((field) => ({
          name: field.name,
          label: field.label,
          mine: <ReadValue field={field} values={asked.values.mine} locale={locale} />,
          theirs: <ReadValue field={field} values={asked.values.theirs} locale={locale} />,
        }))
    : []

  return (
    <form ref={element} noValidate onSubmit={(event) => void submit(event)} className="flex flex-col gap-5">
      {draft.offered && <DraftOffer saved={draft.offered.saved} locale={locale} onRestore={restore} onDiscard={draft.discard} />}
      {refused && problems.length > 0 && (
        <div id={`${idPrefix}-errors`} tabIndex={-1} className="card appear border-danger px-4 py-3">
          <h2 className="font-semibold text-danger">{m('checkForm')}</h2>
          <ul className="flex flex-col gap-1">
            {problems.map(({ name, linked }) => (
              <li key={name} className="wrap-anywhere">
                {linked ? (
                  <a
                    href={`#${idOf(name)}`}
                    className="underline"
                    onClick={(event) => {
                      event.preventDefault()
                      goTo(name)
                    }}
                  >
                    {state.errors[name]?.join(' ')}
                  </a>
                ) : (
                  state.errors[name]?.join(' ')
                )}
              </li>
            ))}
          </ul>
        </div>
      )}
      <Layout
        key={round}
        node={form.layout}
        renderField={row}
        shown={(name) => shown.has(name)}
        wrong={(name) => form.fields.some((field) => field.name === name && inputNames(field).some((input) => state.errors[input]))}
        open={open}
        onOpen={(path, tab) => setOpen((now) => ({ ...now, [path]: tab }))}
      />
      <div data-savebar className="card sticky bottom-4 z-2 flex flex-col gap-2 px-4 py-3 shadow-pop">
        {failure !== undefined && (
          <p role="alert" className="text-danger">
            {m('saveFailed')} {failure}
          </p>
        )}
        {/* The first is what Enter presses. */}
        <div className="flex flex-wrap items-center gap-2">
          <button type="submit" aria-disabled={busy || undefined} className={`${buttonClass('primary')} relative px-8`}>
            {busy && (
              // The turning is its own animation, so the wait has to be around it.
              <span className="wait absolute start-2.5 flex">
                <LoaderCircleIcon aria-hidden="true" className="size-4 motion-safe:animate-spin" />
              </span>
            )}
            {submitLabel ?? m(creating ? 'create' : 'save')}
          </button>
          {creating && !once && (
            <button type="submit" name="another" aria-disabled={busy || undefined} className={buttonClass()}>
              {m('createAnother')}
            </button>
          )}
          {onCancel ? (
            <button type="button" onClick={onCancel} className={buttonClass('quiet')}>
              {m('cancel')}
            </button>
          ) : (
            creating && (
              <Link href={listHref} className={buttonClass('quiet')}>
                {m('cancel')}
              </Link>
            )
          )}
          {busy && <output className="sr-only">{m('saving')}</output>}
          {draft.saved && <span className="appear ms-auto text-[0.8125rem] text-muted">{m('draftSaved')}</span>}
        </div>
      </div>
      {asked && Conflict && (
        <Conflict
          open={clash !== undefined}
          rows={clashes}
          onMine={() => settle(asked.mine)}
          onTheirs={() =>
            settle({ ...asked.mine, ...Object.fromEntries(asked.names.map((name) => [name, asked.theirs.values[name] ?? null])) })
          }
          onCancel={() => setClash(undefined)}
        />
      )}
    </form>
  )
}
