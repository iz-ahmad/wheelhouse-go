import { type FormEvent, useEffect, useReducer, useRef, useState } from 'react'
import { Link } from 'wouter'
import { ApiError } from '../api/client'
import type { FormField, FormSchema, RecordDetail } from '../api/queries'
import { m } from '../messages'
import { buttonClass } from '../ui/Button'
import { visible } from './conditions'
import { Field } from './Field'
import { Layout, tabsHolding } from './Layout'
import { ReadRow } from './ReadRow'
import { inputNames, isDirty, payload, reduce, sameValue, start, type Values } from './state'
import { initialValues } from './values'

export interface Base {
  values: Values
  version: string | null
}

export const recordBase = (record: RecordDetail): Base => ({
  values: Object.fromEntries(Object.entries(record.values).map(([name, input]) => [name, input.value])),
  version: record.version,
})

interface Props {
  slug: string
  form: FormSchema
  /** Undefined while creating. */
  record?: RecordDetail
  listHref: string
  locale: string
  check: (values: Values, name: string, signal: AbortSignal) => Promise<void>
  /** Answers with what the form holds next, or nothing when the page moves on. */
  save: (values: Values, another: boolean) => Promise<Base | undefined>
}

export function FormView({ slug, form, record, listHref, locale, check, save }: Props) {
  const creating = record === undefined
  const mode = creating ? 'create' : 'update'
  const [state, dispatch] = useReducer(reduce, undefined, () => {
    const base = record ? recordBase(record) : { values: initialValues(form.fields), version: null }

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

  // A clean form follows the record. A changed one finds out when it saves.
  if (record && record.version !== seen) {
    setSeen(record.version)
    if (!isDirty(state)) {
      dispatch({ type: 'saved', ...recordBase(record) })
    }
  }

  useEffect(() => {
    if (target) {
      document.getElementById(target.id)?.focus()
    }
  }, [target])

  const shown = visible(form.fields, state.values)
  const editable = (field: FormField) => !field.read_only && (creating || !field.only_on_create)
  const holder = (name: string) => form.fields.find((field) => inputNames(field).includes(name))
  const idOf = (name: string) => {
    const field = holder(name)

    return field?.currency_input === name ? `f-${field.name}-currency` : `f-${name}`
  }
  const goTo = (name: string) => {
    const field = holder(name)
    if (field) {
      setOpen((now) => ({ ...now, ...tabsHolding(form.layout, field.name) }))
      setTarget({ id: idOf(name) })
    }
  }

  const change = (name: string, value: string) => {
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
    check(payload(state, form.fields, mode), name, controller.signal).then(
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

  const submit = async (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault()
    if (running.current) {
      return
    }
    running.current = true
    setBusy(true)
    setFailure(undefined)
    checking.current?.controller.abort()
    const another = (event.nativeEvent as SubmitEvent).submitter?.getAttribute('name') === 'another'

    try {
      const next = await save(payload(state, form.fields, mode), another)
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
        setTarget({ id: 'form-errors' })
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
      return <ReadRow key={name} field={field} values={record?.values ?? {}} locale={locale} />
    }

    return (
      <Field
        key={name}
        field={field}
        id={`f-${name}`}
        values={state.values}
        creating={creating}
        slug={slug}
        related={record?.values[name]}
        errorOf={(input) => state.errors[input]}
        onChange={change}
        onLeave={leave}
      />
    )
  }

  return (
    <form noValidate onSubmit={(event) => void submit(event)} className="flex flex-col gap-4">
      {refused && problems.length > 0 && (
        <div id="form-errors" tabIndex={-1} className="rounded-md border border-danger px-3 py-2">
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
      <div data-savebar className="sticky bottom-0 z-2 -mx-4 flex flex-col gap-2 border-t border-line bg-page px-4 py-3 sm:-mx-6 sm:px-6">
        {failure !== undefined && (
          <p role="alert" className="text-danger">
            {m('saveFailed')} {failure}
          </p>
        )}
        {/* The first is what Enter presses. */}
        <div className="flex flex-wrap gap-2">
          <button type="submit" aria-disabled={busy || undefined} className={buttonClass('primary')}>
            {m(creating ? 'create' : 'save')}
          </button>
          {creating && (
            <>
              <button type="submit" name="another" aria-disabled={busy || undefined} className={buttonClass()}>
                {m('createAnother')}
              </button>
              <Link href={listHref} className={buttonClass('quiet')}>
                {m('cancel')}
              </Link>
            </>
          )}
        </div>
      </div>
    </form>
  )
}
