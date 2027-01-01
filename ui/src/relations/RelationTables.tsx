import { useState } from 'react'
import { useLocation } from 'wouter'
import { useSearch } from 'wouter/use-browser-location'
import { useRecord, useResource } from '../api/queries'
import type { components } from '../api/schema'
import { Tabs } from '../list/Tabs'
import { m } from '../messages'
import { useOnDemand } from '../shell/onDemand'
import { useQueryOfAPart } from '../shell/unsaved'
import { type LinkChange, RelationTable } from './RelationTable'
import { TableHost } from './TableHost'
import { pickTable, tableSearch, tableState } from './tableState'

const loadDialog = () => import('./RecordDialog')
const loadLinks = () => import('./AttachDialog')

interface Dialog {
  /** Tells one opening from the next. */
  id: number
  table: components['schemas']['ApiTable']
  recordKey: string | undefined
  /** Set for a change of links instead of a record's form. */
  link?: LinkChange
  open: boolean
  returnTo: () => HTMLElement | null
}

interface Props {
  slug: string
  recordKey: string
  locale: string
}

/** The records related to one record, a table at a time. */
export default function RelationTables({ slug, recordKey, locale }: Props) {
  const tables = useResource(slug).data?.tables ?? []
  const [path] = useLocation()
  const state = tableState(useSearch())
  const table = pickTable(tables, state.table)
  useQueryOfAPart()
  // Held here, so that Back to another table doesn't take what was typed.
  const [dialog, setDialog] = useState<Dialog>()
  const [RecordDialog, , askDialog] = useOnDemand(loadDialog)
  const [AttachDialog, , askLinks] = useOnDemand(loadLinks)
  // Changing a link changes the parent. Only read from the cache: the page
  // decides when the record is fetched, and doesn't under a changed form.
  const parent = useRecord(slug, recordKey, true).data
  const show = (one: Omit<Dialog, 'id' | 'open'>) => setDialog((now) => ({ ...one, id: (now?.id ?? 0) + 1, open: true }))
  const close = () => setDialog((now) => now && { ...now, open: false })

  if (!table) return null

  return (
    <div className="card overflow-clip">
      {tables.length > 1 && (
        <Tabs
          label={m('relatedRecords')}
          tabs={tables.map(({ name, label }) => ({ name, label, count: false }))}
          current={table.name}
          counts={undefined}
          // Another table starts at its first page, unsearched.
          href={(name) => `${path}${tableSearch({ table: name === tables[0]?.name ? undefined : name, page: 1, sort: '', q: '', cursor: '' })}`}
          locale={locale}
          trash={false}
        />
      )}
      {tables.map((one) => (
        <TableHost key={`${slug}/${recordKey}/${one.name}`} slug={one.slug}>
          {(actions, remove) =>
            one.name === table.name && (
              <RelationTable
                table={one}
                via={`${slug}/${one.name}/${recordKey}`}
                state={state}
                tabbed={tables.length > 1}
                locale={locale}
                actions={actions}
                remove={remove}
                onDialog={(key, returnTo) => {
                  show({ table: one, recordKey: key, returnTo })
                  void askDialog().then((arrived) => arrived || setDialog(undefined))
                }}
                onLink={
                  one.links && parent?.can_update
                    ? (link, returnTo) => {
                        show({ table: one, recordKey: undefined, link, returnTo })
                        void askLinks().then((arrived) => arrived || setDialog(undefined))
                      }
                    : undefined
                }
              />
            )
          }
        </TableHost>
      ))}
      {dialog?.link && AttachDialog && (
        <AttachDialog
          key={dialog.id}
          parent={{ resource: slug, key: recordKey, relation: dialog.table.name }}
          table={dialog.table}
          related={dialog.link.related}
          detaching={dialog.link.detaching}
          locale={locale}
          open={dialog.open}
          returnTo={dialog.returnTo}
          onClose={close}
          onClosed={() => setDialog(undefined)}
        />
      )}
      {dialog && !dialog.link && RecordDialog && (
        <RecordDialog
          key={dialog.id}
          slug={dialog.table.slug}
          singular={dialog.table.singular}
          recordKey={dialog.recordKey}
          via={`${slug}/${dialog.table.name}/${recordKey}`}
          fixed={dialog.table.fixed}
          given={dialog.table.key_field === '' ? undefined : { [dialog.table.key_field]: recordKey }}
          locale={locale}
          open={dialog.open}
          returnTo={dialog.returnTo}
          onClose={close}
          onClosed={() => setDialog(undefined)}
        />
      )}
    </div>
  )
}
