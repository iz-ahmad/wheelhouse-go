import { lazy, Suspense, useState } from 'react'
import { Redirect } from 'wouter'
import { useAction } from '../actions/useAction'
import { ApiError } from '../api/client'
import { type NavigationItem, useCheck, useFormSchema, useRecord, useResource, useSave } from '../api/queries'
import { FormView, recordBase } from '../form/FormView'
import { ReadView } from '../form/ReadView'
import { m } from '../messages'
import { useCrumb, useDraftKey, useHeading } from '../shell/context'
import { useNotice } from '../shell/Notices'
import { PageSkeleton } from '../ui/Skeleton'
import { State } from '../ui/State'
import { NotFound } from './NotFound'
import { lookIn, RecordHeading, Unshown } from './RecordHeading'

const DetailPage = lazy(() => import('./Detail'))
const RelationTables = lazy(() => import('../relations/RelationTables'))

interface Props {
  slug: string
  recordKey: string
  items: NavigationItem[]
  locale: string
  /** The address asks for the form. */
  editing?: boolean
}

/** A record's page: the one its resource reads it on, or else its form. */
export default function RecordPage({ editing = false, ...props }: Props) {
  const resource = useResource(props.slug)

  if (resource.isPending) {
    return <PageSkeleton />
  }
  if (resource.data?.detail === true && !editing) {
    return <DetailPage {...props} />
  }
  // Without a page to read it on, the form is where the record is.
  if (resource.data?.detail === false && editing) {
    return <Redirect to={`/${props.slug}/${encodeURIComponent(props.recordKey)}`} replace />
  }

  // The one query goes down: asked for anew, a failed one would load again,
  // which would take the page back to the skeleton and ask once more.
  return <FormPage {...props} resource={resource} />
}

function FormPage({ slug, recordKey, items, locale, resource }: Omit<Props, 'editing'> & { resource: ReturnType<typeof useResource> }) {
  const [dirty, setDirty] = useState(false)
  const form = useFormSchema(slug)
  const record = useRecord(slug, recordKey, dirty)
  const save = useSave(slug, recordKey)
  const check = useCheck(slug, recordKey)
  const notice = useNotice()
  const draftKey = useDraftKey(form.data?.drafts, slug, recordKey)
  const actions = useAction(slug, {
    unsaved: () => dirty,
    // By hand, since a changed form keeps the record from refetching.
    reread: async () => {
      const { data, error } = await record.refetch()
      if (error instanceof ApiError && error.status === 404) return 'gone'

      return data && !data.can_update ? 'locked' : undefined
    },
  })

  const failure = record.error ?? form.error ?? resource.error
  const status = failure instanceof ApiError ? failure.status : 0
  const label = items.find((item) => item.slug === slug)?.label ?? slug
  // Named only once its heading is on the page to take focus.
  const loaded = record.data && form.data ? record.data.title : undefined
  // What was typed, or an action still at work, keeps a vanished record's page up.
  const gone = status === 404 && !dirty && !actions.busy
  const title = gone ? undefined : status === 403 ? m('denied', { name: label }) : loaded
  const heading = useHeading(title)
  useCrumb(status === 403 ? undefined : title, resource.data?.detail ? `/${slug}/${encodeURIComponent(recordKey)}` : undefined)

  if (gone) {
    return <NotFound trash={lookIn(resource.data)} />
  }
  // What is on screen outlasts a server that can't answer for a while.
  if (status === 403 || !record.data || !form.data || !resource.data) {
    return (
      <Unshown
        status={status}
        heading={heading}
        title={title ?? ''}
        failure={failure}
        onRetry={() => void Promise.all([record.refetch(), form.refetch(), resource.refetch()])}
      />
    )
  }

  return (
    <div className="flex max-w-5xl flex-col gap-5">
      <RecordHeading
        slug={slug}
        recordKey={recordKey}
        record={record.data}
        singular={form.data.singular}
        draftKey={draftKey}
        heading={heading}
        actions={actions}
      />
      {form.data.fields.length === 0 ? (
        <State kind="empty" title={m('noForm')} />
      ) : record.data.can_update || dirty ? (
        <FormView
          slug={slug}
          draftKey={draftKey}
          form={form.data}
          record={record.data}
          listHref={`/${slug}`}
          locale={locale}
          check={check}
          onDirty={setDirty}
          save={async (values) => {
            const saved = await save.mutateAsync(values)
            notice(m('saved'))

            return recordBase(saved)
          }}
        />
      ) : (
        <ReadView form={form.data} record={record.data} locale={locale} />
      )}
      {/* A record with a page of its own has its tables there, not under the form. */}
      {!resource.data.detail && resource.data.tables.length > 0 && (
        <Suspense>
          <RelationTables key={`${slug}/${recordKey}`} slug={slug} recordKey={recordKey} locale={locale} />
        </Suspense>
      )}
    </div>
  )
}
