import Link from 'next/link'
import { useTranslation } from '@/i18n'
import { messages } from '@/features/vacancies/messages'
import { editorMessages } from '@/i18n/messages/vacancies-admin'
import type { Vacancy } from '@/features/vacancies/model'
import { VacancyFacts } from '@/features/vacancies/VacancyCard'

export function VacancyDetail({ vacancy }: { vacancy: Vacancy }): JSX.Element {
  const { t } = useTranslation(messages)
  const { t: e } = useTranslation(editorMessages)
  let sourceUrl: string | null = null
  try { const url = new URL(vacancy.sourceUrl || ''); if ((url.protocol === 'http:' || url.protocol === 'https:') && url.hostname && !url.username && !url.password) sourceUrl = url.href } catch { /* Legacy vacancies may have no valid URL. */ }
  return <>
    <Link href="/vacancies" className="button-ghost mb-6 inline-flex min-h-11 items-center px-3 text-sm"><span aria-hidden="true">←</span> {t('back')}</Link>
    <p className="mb-2 mt-0 text-ink-mute">{vacancy.company}</p>
    <h1 className="my-0 mb-5 text-3xl sm:text-[40px]">{vacancy.title}</h1>
    <VacancyFacts vacancy={vacancy} />
    {sourceUrl && <a className="button my-8 inline-flex min-h-11 items-center" href={sourceUrl} target="_blank" rel="noopener noreferrer">{t('applyLink')}</a>}
    {vacancy.provenance === 'synthetic' && <p className="my-4 text-sm text-ink-mute">{e('provenance')}</p>}
    <section><h2 className="text-xl">{t('description')}</h2><p className="leading-relaxed text-ink-soft">{vacancy.description}</p></section>
    {(['responsibilities', 'requirements', 'conditions'] as const).map(key => <section key={key} className="mt-8"><h2 className="text-xl">{t(key)}</h2><ul className="list-disc space-y-2 pl-5 leading-relaxed text-ink-soft">{vacancy[key].map(item => <li key={item}>{item}</li>)}</ul></section>)}
  </>
}
