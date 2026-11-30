import Head from 'next/head'
import { Footer, NavHeader } from '@/components'
import { useTranslation } from '@/i18n'
import { applicationMessages, VacancyApplicationForm } from '@/features/vacancies/VacancyApplicationForm'
export default function Apply(): JSX.Element {
  const { t } = useTranslation(applicationMessages)
  return <><Head><title>{t('propose')}</title><meta name="robots" content="noindex" /></Head><NavHeader /><main className="mx-auto w-full max-w-6xl px-5 pb-16 pt-8"><h1>{t('propose')}</h1><p className="text-ink-soft">{t('intro')}</p><VacancyApplicationForm /></main><Footer /></>
}
