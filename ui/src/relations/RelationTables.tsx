import { useLocation } from 'wouter'
import { useSearch } from 'wouter/use-browser-location'
import { useResource } from '../api/queries'
import { Tabs } from '../list/Tabs'
import { m } from '../messages'
import { useQueryOfAPart } from '../shell/unsaved'
import { RelationTable } from './RelationTable'
import { pickTable, tableSearch, tableState } from './tableState'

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
      <RelationTable
        key={`${slug}/${recordKey}/${table.name}`}
        table={table}
        via={`${slug}/${table.name}/${recordKey}`}
        state={state}
        tabbed={tables.length > 1}
        locale={locale}
      />
    </div>
  )
}
