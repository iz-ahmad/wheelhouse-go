import { Dialog } from '@base-ui/react/dialog'
import { PlusIcon, XIcon } from 'lucide-react'
import { type ReactNode, useEffect, useId, useRef, useState } from 'react'
import { m } from '../messages'
import { Button, buttonClass } from '../ui/Button'
import { backdropClass } from '../ui/Confirm'
import { useArrived } from '../ui/motion'
import { SelectBox } from '../ui/SelectBox'
import { Choices, Records, YesNo } from './controls'
import { readNumber, writeNumber } from './filters'
import { decimalSeparator } from './format'
import {
  type ApiApplied,
  type ApiCondition,
  arity,
  choicesFor,
  type Group,
  isGroup,
  longestValue,
  mostConditions,
  mostDepth,
  newGroup,
  newRule,
  type Node,
  opLabel,
  problems,
  type Rule,
  rulesOf,
  writeWhere,
} from './where'

export interface BuilderProps {
  open: boolean
  slug: string
  fields: ApiCondition[]
  /** What is being built, which outlasts the dialog. */
  group: Group
  /** Names the records the address holds, and those picked since. */
  named: ApiApplied[]
  onNamed: (picked: ApiApplied) => void
  locale: string
  onChange: (group: Group) => void
  onApply: (where: string) => void
  onClose: () => void
  onClosed: () => void
  /** What takes the focus back. */
  returnTo: () => HTMLElement | null
}

/** The advanced filter: conditions in groups, applied all at once. */
export default function Builder({ open, group, fields, onChange, onApply, onClose, onClosed, returnTo, ...shared }: BuilderProps) {
  const arrived = useArrived()
  const [found, setFound] = useState<ReadonlyMap<string, string>>(new Map())
  const popup = useRef<HTMLDivElement>(null)
  // What takes the focus once it is on the page: a selector.
  const next = useRef<string>(undefined)
  const separator = decimalSeparator(shared.locale)

  useEffect(() => {
    const selector = next.current
    if (selector === undefined) return
    next.current = undefined
    popup.current?.querySelector<HTMLElement>(selector)?.focus()
  })

  const rules = rulesOf(group)
  // Numbered as they are read, which names them.
  const numbers = new Map<string, number>(rules.map((rule, index) => [rule.id, index + 1]))
  const groups = new Map<string, number>()
  const number = (node: Group) => {
    groups.set(node.id, groups.size + 1)
    node.of.filter(isGroup).forEach(number)
  }
  number(group)

  const forget = (id: string) => {
    if (found.has(id) || found.has(group.id)) {
      const rest = new Map(found)
      rest.delete(id)
      rest.delete(group.id)
      setFound(rest)
    }
  }
  const change = (id: string, to: (node: Node) => Node) => {
    forget(id)
    onChange(replace(group, id, to) as Group)
  }
  const add = (to: Group, node: Node) => {
    next.current = focusOf(rulesOf(node)[0]?.id ?? '')
    change(to.id, (now) => (isGroup(now) ? { ...now, of: [...now.of, node] } : now))
  }
  const remove = (gone: Node) => {
    const order = rules.map((rule) => rule.id)
    const inside = rulesOf(gone).map((rule) => rule.id)
    const first = order.indexOf(inside[0] ?? '')
    next.current = focusOf(order[first + inside.length] ?? order[first - 1] ?? `add-${group.id}`)
    forget(gone.id)
    onChange(without(group, gone.id))
  }
  const apply = () => {
    const wrong = problems(group, fields, separator)
    setFound(wrong)
    if (wrong.size === 0) {
      onApply(writeWhere(group))

      return
    }
    const first = rules.find((rule) => wrong.has(rule.id))
    if (first) {
      const row = `[data-rule="${first.id}"]`
      // Marked once drawn. A list of checkboxes has no mark, and its first takes it.
      next.current = `${row} [aria-invalid="true"], ${row}:not(:has([aria-invalid="true"])) :is(input, select, button)`
    }
  }

  const full = rules.length >= mostConditions
  const context: Context = {
    ...shared,
    fields,
    found,
    numbers,
    groups,
    full,
    add,
    remove,
    change,
  }

  return (
    <Dialog.Root
      open={arrived && open}
      onOpenChange={(to) => !to && onClose()}
      onOpenChangeComplete={(to) => {
        if (!to) {
          setFound(new Map())
          onClosed()
        }
      }}
    >
      <Dialog.Portal>
        <Dialog.Backdrop className={backdropClass} />
        <Dialog.Popup
          ref={popup}
          initialFocus={() => popup.current?.querySelector<HTMLElement>('[data-rule] :is(select, input, button)') ?? true}
          finalFocus={() => returnTo() ?? true}
          className="pop fixed inset-0 z-30 flex flex-col bg-card shadow-pop [--pop:var(--wh-slow)] sm:inset-x-4 sm:top-[8dvh] sm:bottom-auto sm:mx-auto sm:max-h-[84dvh] sm:max-w-3xl sm:rounded-xl sm:border sm:border-line"
        >
          <div className="flex items-center justify-between gap-2 border-b border-line px-4 py-2">
            <Dialog.Title className="text-base font-semibold">{m('advancedFilter')}</Dialog.Title>
            <Dialog.Close className={buttonClass('quiet')} aria-label={m('close')}>
              <XIcon aria-hidden="true" className="size-4" />
            </Dialog.Close>
          </div>
          <form
            noValidate
            className="flex min-h-0 grow flex-col"
            onSubmit={(event) => {
              event.preventDefault()
              apply()
            }}
          >
            <div className="min-h-0 grow overflow-y-auto p-4">
              <GroupEditor group={group} depth={1} {...context} />
            </div>
            <div className="flex flex-wrap items-center justify-end gap-3 border-t border-line p-3">
              {found.has(group.id) && (
                <p role="alert" className="grow text-danger">
                  {found.get(group.id)}
                </p>
              )}
              <button type="submit" className={`${buttonClass('primary')} max-sm:w-full`}>
                {m('whereApply')}
              </button>
            </div>
          </form>
        </Dialog.Popup>
      </Dialog.Portal>
    </Dialog.Root>
  )
}

interface Context {
  slug: string
  fields: ApiCondition[]
  named: ApiApplied[]
  onNamed: (picked: ApiApplied) => void
  locale: string
  found: ReadonlyMap<string, string>
  numbers: ReadonlyMap<string, number>
  groups: ReadonlyMap<string, number>
  full: boolean
  add: (to: Group, node: Node) => void
  remove: (gone: Node) => void
  change: (id: string, to: (node: Node) => Node) => void
}

const focusOf = (id: string) => `[data-focus="${id}"]`

function replace(node: Node, id: string, to: (node: Node) => Node): Node {
  if (node.id === id) return to(node)

  return isGroup(node) ? { ...node, of: node.of.map((one) => replace(one, id, to)) } : node
}

// A group left with nothing goes too.
function without(group: Group, id: string): Group {
  const of = group.of
    .filter((one) => one.id !== id)
    .map((one) => (isGroup(one) ? without(one, id) : one))
    .filter((one) => !isGroup(one) || one.of.length > 0)

  return { ...group, of }
}

function GroupEditor({ group, depth, parent, ...context }: Context & { group: Group; depth: number; parent?: number }) {
  const number = context.groups.get(group.id) ?? 1
  const name = parent === undefined ? m('whereGroup', { number }) : m('whereGroupIn', { number, parent })
  const id = useId()
  const reason = context.full
    ? m('whereTooMany', { count: mostConditions })
    : depth >= mostDepth
      ? m('whereTooDeep', { count: mostDepth })
      : undefined
  const deeper = !context.full && depth < mostDepth

  return (
    <fieldset aria-label={name} className={`flex min-w-0 flex-col gap-3 ${parent === undefined ? '' : 'rounded-lg border border-line p-3'}`}>
      <label className="flex items-center gap-2">
        <span className="font-medium">{m('whereMatch')}</span>
        <span className="w-44">
          <SelectBox
            value={group.any ? 'any' : 'all'}
            onChange={(event) => {
              const any = event.target.value === 'any'
              context.change(group.id, (node) => ({ ...node, any }))
            }}
          >
            <option value="all">{m('whereAll')}</option>
            <option value="any">{m('whereAny')}</option>
          </SelectBox>
        </span>
      </label>
      {group.of.map((node) =>
        isGroup(node) ? (
          <GroupEditor key={node.id} {...context} group={node} depth={depth + 1} parent={number} />
        ) : (
          <RuleEditor key={node.id} rule={node} {...context} />
        ),
      )}
      <div className="flex flex-wrap items-center gap-2">
        <Button
          data-focus={`add-${group.id}`}
          aria-disabled={context.full || undefined}
          aria-describedby={context.full ? id : undefined}
          className="aria-disabled:opacity-50"
          onClick={() => !context.full && context.add(group, newRule())}
        >
          <PlusIcon aria-hidden="true" className="size-4" />
          {m('whereAddCondition')}
        </Button>
        <Button
          variant="quiet"
          aria-disabled={!deeper || undefined}
          aria-describedby={deeper ? undefined : id}
          className="aria-disabled:opacity-50"
          onClick={() => deeper && context.add(group, newGroup(!group.any))}
        >
          <PlusIcon aria-hidden="true" className="size-4" />
          {m('whereAddGroup')}
        </Button>
        {parent !== undefined && (
          <Button variant="quiet" className="ms-auto" onClick={() => context.remove(group)}>
            {m('whereRemoveGroup', { number })}
          </Button>
        )}
      </div>
      {reason && (
        <p id={id} className="text-[0.8125rem] text-muted">
          {reason}
        </p>
      )}
    </fieldset>
  )
}

const initial = (op: string): string[] => {
  const takes = arity(op)

  return takes === 1 ? [''] : takes === 2 ? ['', ''] : []
}

// What was typed stays for a comparison that can take it.
function kept(rule: Rule, op: string): string[] {
  const from = arity(rule.op)
  const to = arity(op)
  if (rule.op === 'last' || op === 'last') return initial(op)
  if (from === to) return rule.values
  if (from === 1 && to === 2) return [rule.values[0] ?? '', '']
  if (from === 2 && to === 1) return [rule.values[0] ?? '']

  return initial(op)
}

function RuleEditor({ rule, ...context }: Context & { rule: Rule }) {
  const number = context.numbers.get(rule.id) ?? 1
  const field = context.fields.find((one) => one.name === rule.field)
  const gone = rule.field !== '' && !(field && choicesFor(field).includes(rule.op))
  const says = context.found.get(rule.id)
  const id = useId()
  const set = (next: Partial<Rule>) => context.change(rule.id, () => ({ ...rule, ...next }))

  return (
    <fieldset
      data-rule={rule.id}
      aria-describedby={says && !gone ? id : undefined}
      className="flex min-w-0 flex-col gap-2 border-b border-line pb-3 sm:border-b-0 sm:pb-0"
    >
      <legend className="sr-only">{m('whereCondition', { number })}</legend>
      <div className="flex flex-col gap-2 sm:flex-row sm:items-start">
        {gone ? (
          <p className="min-h-9 grow content-center text-danger">{m('whereGone')}</p>
        ) : (
          <>
            <div className="sm:w-48 sm:shrink-0">
              <SelectBox
                data-focus={rule.id}
                aria-label={m('whereField')}
                aria-invalid={(says !== undefined && rule.field === '') || undefined}
                value={rule.field}
                onChange={(event) => {
                  const to = context.fields.find((one) => one.name === event.target.value)
                  const op = to ? (choicesFor(to)[0] ?? '') : ''
                  set({ field: to?.name ?? '', op, values: to?.kind === 'boolean' ? ['true'] : initial(op) })
                }}
              >
                {rule.field === '' && <option value="">{m('whereChooseField')}</option>}
                {context.fields.map((one) => (
                  <option key={one.name} value={one.name}>
                    {one.label}
                  </option>
                ))}
              </SelectBox>
            </div>
            {field && (
              <>
                <div className="sm:w-48 sm:shrink-0">
                  <SelectBox aria-label={m('whereComparison')} value={rule.op} onChange={(event) => set({ op: event.target.value, values: kept(rule, event.target.value) })}>
                    {choicesFor(field).map((op) => (
                      <option key={op} value={op}>
                        {opLabel(field, op)}
                      </option>
                    ))}
                  </SelectBox>
                </div>
                <div className="flex min-w-0 grow flex-col gap-2">
                  <Values rule={rule} field={field} invalid={says !== undefined} describedBy={says ? id : undefined} onValues={(values) => set({ values })} {...context} />
                </div>
              </>
            )}
          </>
        )}
        <Button
          data-focus={gone ? rule.id : undefined}
          variant="quiet"
          className="shrink-0 self-end sm:ms-auto sm:self-start"
          aria-label={m('whereRemoveCondition', { number })}
          onClick={() => context.remove(rule)}
        >
          <XIcon aria-hidden="true" className="size-4" />
        </Button>
      </div>
      {says && !gone && (
        <p id={id} className="text-[0.8125rem] text-danger wrap-anywhere">
          {says}
        </p>
      )}
    </fieldset>
  )
}

interface ValuesProps extends Pick<Context, 'slug' | 'named' | 'onNamed' | 'locale'> {
  rule: Rule
  field: ApiCondition
  invalid: boolean
  describedBy: string | undefined
  onValues: (values: string[]) => void
}

function Values({ rule, field, slug, named, onNamed, locale, invalid, describedBy, onValues }: ValuesProps) {
  const takes = arity(rule.op)

  if (takes === 0) return null
  if (takes === 'list') {
    if (field.kind === 'select') {
      return <Choices filter={field} given={rule.values} onChange={onValues} />
    }
    const known = named.filter((one) => one.field === field.name).flatMap((one) => one.choices)

    return <Records slug={slug} filter={field} given={rule.values} named={known} onChange={onValues} onNamed={(option) => onNamed({ field: field.name, choices: [option] })} />
  }
  if (field.kind === 'boolean') {
    return <YesNo any={false} given={rule.values[0] ?? ''} onChange={(value) => onValues([value])} />
  }

  const input = (index: number, label: string, shown?: ReactNode) => {
    const value = rule.values[index] ?? ''
    const set = (next: string) => onValues(rule.values.map((one, at) => (at === index ? next : one)))
    const common = { className: 'field', 'aria-label': label, 'aria-invalid': invalid || undefined, 'aria-describedby': describedBy }
    if (field.kind === 'number_range' && rule.op !== 'last') {
      const separator = decimalSeparator(locale)

      return (
        <input
          {...common}
          type="text"
          inputMode="decimal"
          maxLength={40}
          // One that is no number is kept as typed, behind a mark.
          value={value.startsWith('!') ? value.slice(1) : writeNumber(value, separator)}
          onChange={(event) => {
            const typed = event.target.value
            set(readNumber(typed, separator) ?? (typed === '' ? '' : `!${typed}`))
          }}
        />
      )
    }
    const type = field.kind === 'date_range' && rule.op !== 'last' ? 'date' : 'text'

    return (
      <span className="flex items-center gap-2">
        <input
          {...common}
          type={type}
          inputMode={field.kind === 'text' || type === 'date' ? undefined : 'numeric'}
          maxLength={field.kind === 'text' ? longestValue : 10}
          dir="auto"
          value={value}
          onChange={(event) => set(event.target.value)}
        />
        {shown}
      </span>
    )
  }

  if (takes === 2) {
    return (
      <div className="grid grid-cols-2 gap-2">
        {input(0, m('from'))}
        {input(1, m('to'))}
      </div>
    )
  }
  if (rule.op === 'last') {
    return input(0, m('whereNumberDays'), <span className="text-muted">{m('whereDaysUnit')}</span>)
  }

  return input(0, field.kind === 'related' ? m('whereHowMany') : m('whereValue'))
}
