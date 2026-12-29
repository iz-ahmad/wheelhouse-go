import { AlertDialog } from '@base-ui/react/alert-dialog'
import { type FormEvent, type ReactNode, type RefObject, useEffect, useReducer, useRef, useState } from 'react'
import { ApiError } from '../api/client'
import { type ApiAction, type FormSchema, useActionForm } from '../api/queries'
import { visible } from '../form/conditions'
import { Field } from '../form/Field'
import type { Option } from '../form/fields/BelongsTo'
import { Layout, tabsHolding } from '../form/Layout'
import { inputNames, isDirty, payload, reduce, start, type Values } from '../form/state'
import { initialValues } from '../form/values'
import { m } from '../messages'
import { useUnsaved } from '../shell/unsaved'
import { Button, buttonClass } from '../ui/Button'
import { backdropClass, popupClass } from '../ui/Confirm'
import { useArrived } from '../ui/motion'
import { sessionEnded } from './useAction'

interface Props {
  slug: string
  action: ApiAction
  /** What it is for, such as a record's title, or ''. */
  about: string
  /** In place of the action's name. */
  title?: string
  /** A line under the question, about how it will run. */
  note?: string | undefined
  /** What a run tells, in place of the question. */
  report?: ReactNode
  /** Read out when it changes. Given from the start, so that the first words are too. */
  said?: string
  /** How far a run is, under the question it was asked from. */
  progress?: ReactNode
  /** Given when running can be stopped, which Cancel then does. */
  onStop?: () => void
  /** Stop has been pressed, and the part in hand isn't over. */
  stopping?: boolean
  /** Keeps Escape from closing it. */
  locked?: boolean
  open: boolean
  returnTo: () => HTMLElement | null
  /** Rejects with what kept it from running. What it answers is called once what was typed is let go. */
  onSubmit: (values: Values) => Promise<void | (() => void)>
  onClose: () => void
  /** Called once it has moved out. */
  onClosed: () => void
}

/** What is asked before an action runs: its question, and its form. */
export default function ActionDialog(props: Props) {
  const { slug, action, about, title, note, report, said, locked, open, returnTo, onClose, onClosed } = props
  const arrived = useArrived()
  const form = useActionForm(slug, action.name, action.form)
  const way = useRef<HTMLButtonElement>(null)
  const runningRef = useRef(false)
  const close = () => {
    if ((report !== undefined || !runningRef.current) && !locked) onClose()
  }

  return (
    <AlertDialog.Root
      open={arrived && open}
      onOpenChange={(next) => !next && close()}
      onOpenChangeComplete={(next) => !next && onClosed()}
    >
      <AlertDialog.Portal>
        <AlertDialog.Backdrop className={backdropClass} />
        <AlertDialog.Popup
          initialFocus={() => document.querySelector<HTMLElement>('[data-first] :is(input, select, textarea, button)') ?? way.current}
          finalFocus={() => {
            const back = returnTo()

            return back?.isConnected ? back : true
          }}
          className={popupClass}
        >
          <AlertDialog.Title className="text-base font-semibold wrap-anywhere">{title ?? action.label}</AlertDialog.Title>
          {report === undefined && (about !== '' || action.confirm !== '' || note !== undefined) && (
            <AlertDialog.Description render={<div />} className="flex flex-col gap-3 wrap-anywhere">
              {about !== '' && <p className="font-medium">{about}</p>}
              {action.confirm !== '' && <p className="text-muted">{action.confirm}</p>}
              {note !== undefined && <p className="text-muted">{note}</p>}
            </AlertDialog.Description>
          )}
          {report !== undefined ? (
            report
          ) : action.form && !form.data ? (
            <>
              {form.error ? (
                <p role="alert" className="text-danger wrap-anywhere">
                  {form.error.message}
                </p>
              ) : (
                <output className="wait text-muted">{m('loading')}</output>
              )}
              <div className="mt-2 flex flex-wrap justify-end gap-2">
                <button type="button" ref={way} className={buttonClass()} onClick={close}>
                  {m('cancel')}
                </button>
                {form.error && <Button onClick={() => void form.refetch()}>{m('retry')}</Button>}
              </div>
            </>
          ) : (
            <Question {...props} schema={form.data} runningRef={runningRef} way={way} onClose={close} />
          )}
          {said !== undefined && <output className="sr-only">{said}</output>}
        </AlertDialog.Popup>
      </AlertDialog.Portal>
    </AlertDialog.Root>
  )
}

type QuestionProps = Props & {
  schema: FormSchema | undefined
  runningRef: RefObject<boolean>
  way: RefObject<HTMLButtonElement | null>
}

function Question({ slug, action, schema, runningRef, way, progress, onSubmit, onStop, stopping, onClose }: QuestionProps) {
  const fields = schema?.fields ?? []
  const [state, dispatch] = useReducer(reduce, undefined, () => start(initialValues(fields), null))
  const [picked, setPicked] = useState<Record<string, Option>>({})
  const [open, setOpen] = useState<Record<string, number>>({})
  const [busy, setBusy] = useState(false)
  const [done, setDone] = useState(false)
  const [failure, setFailure] = useState<string>()
  const [target, setTarget] = useState<{ id: string }>()
  const form = useRef<HTMLFormElement>(null)
  // What was typed outlasts an ended session, as a record's form does.
  const letGo = useUnsaved(!done && isDirty(state))

  // The form may arrive after the dialog has taken the focus.
  useEffect(() => {
    form.current?.querySelector<HTMLElement>('[data-first] :is(input, select, textarea, button)')?.focus()
  }, [])
  useEffect(() => {
    if (target) document.getElementById(target.id)?.focus()
  }, [target])

  const shown = visible(fields, state.values)
  const change = (name: string, value: string) => {
    if (!runningRef.current) dispatch({ type: 'change', name, value })
  }

  const submit = async (event: FormEvent) => {
    event.preventDefault()
    if (runningRef.current) return
    runningRef.current = true
    setBusy(true)
    setFailure(undefined)
    try {
      const then = await onSubmit(payload(state, fields, 'create'))
      // Held until it has closed, or a second press would run it again.
      letGo()
      setDone(true)
      then?.()
    } catch (error) {
      runningRef.current = false
      setBusy(false)
      if (sessionEnded(error)) return
      const errors = error instanceof ApiError && error.status === 422 ? error.errors : {}
      const first = fields
        .filter((field) => shown.has(field.name))
        .flatMap(inputNames)
        .find((name) => errors[name])
      if (first && schema) {
        dispatch({ type: 'errors', errors })
        setOpen((now) => ({ ...now, ...tabsHolding(schema.layout, first) }))
        setTarget({ id: `a-${first}` })
      } else {
        setFailure(error instanceof Error ? error.message : String(error))
      }
    }
  }

  const first = fields.find((field) => shown.has(field.name))?.name
  const row = (name: string) => {
    const field = fields.find((one) => one.name === name)

    return (
      field && (
        <div key={name} data-first={name === first ? '' : undefined}>
          <Field
            field={field}
            id={`a-${name}`}
            values={state.values}
            creating
            slug={slug}
            source={{ action: action.name }}
            related={picked[name]}
            onPick={(option) => {
              if (option) setPicked((now) => ({ ...now, [name]: option }))
              change(name, option?.value ?? '')
            }}
            errorOf={(input) => state.errors[input]}
            onChange={change}
            onLeave={() => {}}
          />
        </div>
      )
    )
  }

  return (
    <form ref={form} noValidate onSubmit={(event) => void submit(event)} className="flex flex-col gap-3">
      {schema && (
        <Layout
          node={schema.layout}
          carded
          renderField={row}
          shown={(name) => shown.has(name)}
          wrong={(name) => fields.some((field) => field.name === name && inputNames(field).some((input) => state.errors[input]))}
          open={open}
          onOpen={(path, tab) => setOpen((now) => ({ ...now, [path]: tab }))}
        />
      )}
      {failure !== undefined && (
        <p role="alert" className="text-danger wrap-anywhere">
          {failure}
        </p>
      )}
      {busy && progress}
      <div className="mt-2 flex flex-wrap justify-end gap-2">
        <button
          type="button"
          ref={way}
          aria-disabled={(busy && (!onStop || stopping)) || undefined}
          className={buttonClass()}
          onClick={busy && onStop ? onStop : onClose}
        >
          {busy && onStop ? m('stop') : m('cancel')}
        </button>
        <button type="submit" aria-disabled={busy || undefined} className={buttonClass(action.danger ? 'danger' : 'primary')}>
          {action.label}
        </button>
      </div>
    </form>
  )
}
