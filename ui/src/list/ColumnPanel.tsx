import { Popover } from '@base-ui/react/popover'
import { type ComponentProps, type ReactNode, type Ref, useState } from 'react'
import type { components } from '../api/schema'
import { m } from '../messages'
import { Button } from '../ui/Button'
import { useArrived } from '../ui/motion'
import { changedColumns, type ColumnChoice, resetColumns, shownColumn } from './columns'

export interface ColumnPanelProps {
  columns: components['schemas']['ApiColumn'][]
  chosen: ColumnChoice
  /** False until the saved choice has been asked for, so a click can't undo it. */
  ready: boolean
  onChoose: (changes: ColumnChoice) => void
  trigger: ComponentProps<'button'>
  face: ReactNode
  triggerRef: Ref<HTMLButtonElement>
  defaultOpen: boolean
}

export default function ColumnPanel({ columns, chosen, ready, onChoose, trigger, face, triggerRef, defaultOpen }: ColumnPanelProps) {
  const [open, setOpen] = useState(defaultOpen)
  const arrived = useArrived()

  return (
    <Popover.Root open={arrived && open} onOpenChange={setOpen}>
      <Popover.Trigger {...trigger} ref={triggerRef}>
        {face}
      </Popover.Trigger>
      <Popover.Portal>
        <Popover.Positioner align="end" sideOffset={4} className="z-20">
          <Popover.Popup className="menu pop flex max-h-(--available-height) w-64 max-w-[calc(100vw-1rem)] flex-col overflow-y-auto p-3">
            <Popover.Title className="mb-1 font-medium">{m('columns')}</Popover.Title>
            {columns.map((column, index) => (
              <label key={column.name} className="flex min-h-8 cursor-pointer items-center gap-2 wrap-anywhere has-disabled:cursor-default">
                <input
                  type="checkbox"
                  className="size-4 shrink-0 accent-mark"
                  checked={shownColumn(column, index, chosen)}
                  // The way into a record stays.
                  disabled={index === 0 || !ready}
                  onChange={(event) => onChoose({ [column.name]: event.target.checked })}
                />
                {column.label}
              </label>
            ))}
            {ready && changedColumns(columns, chosen) && (
              <Button
                variant="quiet"
                className="mt-1 self-start"
                onClick={(event) => {
                  // The button goes once there is nothing to reset.
                  event.currentTarget.parentElement?.querySelector<HTMLInputElement>('input:not(:disabled)')?.focus()
                  onChoose(resetColumns(columns))
                }}
              >
                {m('resetColumns')}
              </Button>
            )}
          </Popover.Popup>
        </Popover.Positioner>
      </Popover.Portal>
    </Popover.Root>
  )
}
