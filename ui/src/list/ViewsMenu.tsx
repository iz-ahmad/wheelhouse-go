import { Menu } from '@base-ui/react/menu'
import { CheckIcon, PencilIcon, PlusIcon, RefreshCwIcon, Trash2Icon } from 'lucide-react'
import { type ComponentProps, type ReactNode, type Ref, useRef, useState } from 'react'
import { useViewWrites, type View } from '../api/queries'
import { m } from '../messages'
import { useNotice } from '../shell/Notices'
import Confirm from '../ui/Confirm'
import { useArrived } from '../ui/motion'
import ViewDialog from './ViewDialog'

export interface ViewsMenuProps {
  slug: string
  /** Undefined until they arrive, or when they couldn't be loaded. */
  views: View[] | undefined
  failed: boolean
  /** The view the address matches. */
  selected: View | undefined
  /** The view last opened, when the list has moved on from it. */
  left: View | undefined
  /** What a view of the list as it is would keep. */
  query: string
  onOpen: (view: View) => void
  onSaved: (view: View) => void
  trigger: ComponentProps<'button'>
  face: ReactNode
  triggerRef: Ref<HTMLButtonElement>
  defaultOpen: boolean
}

// `open` turns false while the dialog moves out.
type Asked = { open: boolean } & ({ what: 'save' } | { what: 'rename' | 'delete'; view: View })

export default function ViewsMenu(props: ViewsMenuProps) {
  const { slug, views, failed, selected, left, query, onOpen, onSaved, trigger, face, triggerRef, defaultOpen } = props
  const [open, setOpen] = useState(defaultOpen)
  const [asked, setAsked] = useState<Asked>()
  const arrived = useArrived()
  const notice = useNotice()
  const { add, change, remove } = useViewWrites(slug)
  const button = useRef<HTMLButtonElement | null>(null)
  const take = (element: HTMLButtonElement | null) => {
    button.current = element

    return typeof triggerRef === 'function' ? triggerRef(element) : undefined
  }
  // A frame later: WebKit skips the fade when a dialog closes during its Escape.
  const close = () => requestAnimationFrame(() => setAsked((now) => now && { ...now, open: false }))
  const closed = () => {
    remove.reset()
    setAsked(undefined)
  }
  const done = (text: string) => {
    close()
    notice(text)
  }

  return (
    <>
      <Menu.Root open={arrived && open} onOpenChange={setOpen}>
        <Menu.Trigger {...trigger} ref={take}>
          {face}
        </Menu.Trigger>
        <Menu.Portal>
          <Menu.Positioner align="end" sideOffset={4} className="z-20">
            <Menu.Popup className="menu pop max-h-(--available-height) w-64 max-w-[calc(100vw-1rem)] overflow-y-auto p-1">
              {failed ? (
                // An item, since a menu has to hold one.
                <Menu.Item disabled className="px-2 py-1.5 text-danger">
                  {m('viewsFailed')}
                </Menu.Item>
              ) : !views ? (
                <Menu.Item disabled className="px-2 py-1.5 text-muted">
                  {m('loading')}
                </Menu.Item>
              ) : (
                <>
                  {views.length === 0 && <p className="px-2 py-1.5 text-muted">{m('noViews')}</p>}
                  <Menu.RadioGroup value={selected?.id ?? null}>
                    {views.map((view) => (
                      <Menu.RadioItem key={view.id} value={view.id} closeOnClick onClick={() => onOpen(view)} className="menu-item">
                        <span className="grow wrap-anywhere">{view.name}</span>
                        <Menu.RadioItemIndicator>
                          <CheckIcon aria-hidden="true" className="size-4" />
                        </Menu.RadioItemIndicator>
                      </Menu.RadioItem>
                    ))}
                  </Menu.RadioGroup>
                  <Menu.Separator className="my-1 h-px bg-line" />
                  {left && (
                    <Menu.Item
                      className="menu-item"
                      onClick={() =>
                        change.mutate(
                          { ...left, query },
                          { onSuccess: () => notice(m('viewUpdated')), onError: (error) => notice(error.message, { asks: true }) },
                        )
                      }
                    >
                      <RefreshCwIcon aria-hidden="true" className="size-4 shrink-0" />
                      <span className="wrap-anywhere">{m('updateView', { name: left.name })}</span>
                    </Menu.Item>
                  )}
                  {selected && (
                    <>
                      <Menu.Item className="menu-item" onClick={() => setAsked({ open: true, what: 'rename', view: selected })}>
                        <PencilIcon aria-hidden="true" className="size-4" />
                        {m('renameView')}
                      </Menu.Item>
                      <Menu.Item className="menu-item" onClick={() => setAsked({ open: true, what: 'delete', view: selected })}>
                        <Trash2Icon aria-hidden="true" className="size-4" />
                        {m('delete')}
                      </Menu.Item>
                    </>
                  )}
                  <Menu.Item className="menu-item" onClick={() => setAsked({ open: true, what: 'save' })}>
                    <PlusIcon aria-hidden="true" className="size-4" />
                    {m('saveView')}
                  </Menu.Item>
                </>
              )}
            </Menu.Popup>
          </Menu.Positioner>
        </Menu.Portal>
      </Menu.Root>
      {(asked?.what === 'save' || asked?.what === 'rename') && (
        <ViewDialog
          open={asked.open}
          title={m(asked.what === 'save' ? 'saveViewTitle' : 'renameViewTitle')}
          name={asked.what === 'rename' ? asked.view.name : ''}
          returnTo={button}
          onClose={close}
          onClosed={closed}
          onSave={async (name) => {
            if (asked.what === 'save') {
              onSaved(await add.mutateAsync({ name, query }))
              done(m('viewSaved'))
            } else {
              // Its own list, not what is on screen now.
              await change.mutateAsync({ ...asked.view, name })
              done(m('viewRenamed'))
            }
          }}
        />
      )}
      {asked?.what === 'delete' && (
        <Confirm
          open={asked.open}
          title={m('deleteViewTitle', { name: asked.view.name })}
          hint={m('deleteViewHint')}
          cancel={m('cancel')}
          confirm={m('delete')}
          danger
          busy={remove.isPending}
          failure={remove.error?.message}
          onCancel={close}
          onClosed={closed}
          onConfirm={() => asked.open && !remove.isPending && remove.mutate(asked.view.id, { onSuccess: () => done(m('viewDeleted')) })}
        />
      )}
    </>
  )
}
