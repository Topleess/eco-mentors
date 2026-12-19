import { FilterPill } from '@/components/ui/FilterPill'
import { useTranslation } from '@/i18n'
import { messages } from '@/features/vacancies/messages'
import type { DictionaryEntry, Vacancy } from '@/features/vacancies/model'

interface VacancyFiltersProps {
  vacancies: Vacancy[]
  industries: Pick<DictionaryEntry, 'id' | 'name'>[]
  industry: string
  workFormat: string
  onIndustryChange: (value: string) => void
  onWorkFormatChange: (value: string) => void
}


export function VacancyFilters({ vacancies, industries, industry, workFormat, onIndustryChange, onWorkFormatChange }: VacancyFiltersProps): JSX.Element {
  const { t } = useTranslation(messages)
  const all = { value: '', label: t('all'), count: vacancies.length }
  const industryOptions = industries.map(({ id, name }) => ({ value: id, label: name, count: vacancies.filter(row => row.industryId === id).length }))
  const formatOptions = [...new Set(vacancies.map(row => row.workFormat))].map(value => ({ value, label: t(value), count: vacancies.filter(row => row.workFormat === value).length }))
  return <div className="flex flex-wrap items-center gap-2">
    <FilterPill label={t('industry')} value={industry} options={[all, ...industryOptions]} onChange={onIndustryChange} />
    <FilterPill label={t('workFormat')} value={workFormat} options={[all, ...formatOptions]} onChange={onWorkFormatChange} />
  </div>
}
