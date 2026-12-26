import { useLocation } from 'wouter'
import { ApiError } from '../api/client'
import { useCheck, useCreate, useFormSchema, useResource } from '../api/queries'
import { FormView } from '../form/FormView'
import { initialValues } from '../form/values'
import { inSentence } from '../form/words'
import { m } from '../messages'
import { useCrumb, useDraftKey, useHeading, useStillHere } from '../shell/context'
import { useNotice } from '../shell/Notices'
import { release } from '../shell/unsaved'
import { Button } from '../ui/Button'
import { State } from '../ui/State'
import { NotFound } from './NotFound'

export default function CreatePage({ slug, locale }: { slug: string; locale: string }) {
  const [, navigate] = useLocation()
  const resource = useResource(slug)
  const form = useFormSchema(slug)
  const create = useCreate(slug)
  const check = useCheck(slug)
  const notice = useNotice()
  const here = useStillHere()
  const draftKey = useDraftKey(form.data?.drafts, slug, null)

  const failure = resource.error ?? form.error
  const status = failure instanceof ApiError ? failure.status : 0
  const label = resource.data?.label ?? ''
  const denied = status === 403 || resource.data?.can_create === false
  const title =
    status === 404
      ? undefined
      : denied
        ? m('createDenied', { name: label || slug })
        : // Named only once its heading is on the page to take focus.
          resource.data && form.data && m('newOne', { name: inSentence(resource.data.singular, locale) })
  const heading = useHeading(title)
  useCrumb(denied ? undefined : title)

  if (status === 404) {
    return <NotFound />
  }
  if (denied) {
    return <State kind="denied" as="h1" headingRef={heading} title={title ?? ''} hint={m('deniedHint')} />
  }
  if (!resource.data || !form.data) {
    return failure ? (
      <State
        kind="error"
        title={m('loadFailed')}
        hint={failure.message}
        action={<Button onClick={() => void Promise.all([resource.refetch(), form.refetch()])}>{m('retry')}</Button>}
      />
    ) : (
      <output>{m('loading')}</output>
    )
  }
  const singular = resource.data.singular
  const fields = form.data.fields

  return (
    <div className="mx-auto flex max-w-4xl flex-col gap-4">
      <h1 ref={heading} tabIndex={-1} className="text-xl font-semibold wrap-anywhere">
        {title}
      </h1>
      <FormView
        slug={slug}
        draftKey={draftKey}
        form={form.data}
        listHref={`/${slug}`}
        locale={locale}
        check={check}
        save={async (values, another) => {
          const { key } = await create.mutateAsync(values)
          if (!another && here()) {
            release()
            navigate(`/${slug}/${encodeURIComponent(key)}`)
          }
          notice(m('created', { name: singular }))

          return another ? { values: initialValues(fields), version: null } : undefined
        }}
      />
    </div>
  )
}
