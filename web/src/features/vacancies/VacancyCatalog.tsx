import { useState } from 'react'
import Link from 'next/link'
import { useTranslation } from '@/i18n'
import { messages } from '@/features/vacancies/messages'
import type { DictionaryEntry, Vacancy } from '@/features/vacancies/model'
import { VacancyCard } from '@/features/vacancies/VacancyCard'
import MentorsSearch from '@/components/mentors/MentorsSearch'
import { VacancyFilters } from '@/features/vacancies/VacancyFilters'

export function VacancyCatalog({ vacancies, industries }: { vacancies: Vacancy[]; industries: Pick<DictionaryEntry, 'id' | 'name'>[] }): JSX.Element {
  const { t } = useTranslation(messages)
  const [search, setSearch] = useState('')
  const [industry, setIndustry] = useState('')
  const [workFormat, setWorkFormat] = useState('')
  const published = vacancies.filter(row => row.status === 'published' || row.status === 'archived')
  const catalogIndustries = new Map(industries.map(item => [item.id, item]))
  for (const row of published) {
    if (row.industryId && !catalogIndustries.has(row.industryId)) catalogIndustries.set(row.industryId, { id: row.industryId, name: row.industry })
  }
  const query = search.trim().toLocaleLowerCase()
  const filtered = published.filter(row => (!industry || row.industryId === industry) && (!workFormat || row.workFormat === workFormat) && `${row.title} ${row.company} ${row.location}`.toLocaleLowerCase().includes(query))
  const reset = () => { setSearch(''); setIndustry(''); setWorkFormat('') }
  return <>
    <h1 className="my-0 text-3xl sm:text-[40px]">{t('title')}</h1><Link href="/vacancies/apply" className="button-secondary mt-4 inline-flex min-h-11">Предложить вакансию</Link>
    <div className="mt-6 space-y-4">
      <MentorsSearch value={search} onChange={setSearch} placeholder={t('searchPlaceholder')} ariaLabel={t('search')} />
      <VacancyFilters vacancies={published} industries={[...catalogIndustries.values()]} industry={industry} workFormat={workFormat} onIndustryChange={setIndustry} onWorkFormatChange={setWorkFormat} />
    </div>
    <div className="my-4 flex flex-wrap items-center justify-between gap-3"><p role="status" aria-live="polite" className="meta-mono my-0 text-ink-mute">{t('count', { count: filtered.length })}</p><button type="button" className="button-ghost min-h-11 px-3 text-sm" onClick={reset}>{t('reset')}</button></div>
    {filtered.length ? <div className="grid gap-4 lg:grid-cols-2">{filtered.map(vacancy => <VacancyCard key={vacancy.id} vacancy={vacancy} />)}</div> : <section className="py-10 text-center"><h2 className="text-xl">{t('empty')}</h2><p className="text-ink-mute">{t('emptyHelp')}</p></section>}
  </>
}
