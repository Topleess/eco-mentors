import Head from 'next/head'
import Link from 'next/link'
import { Footer, MetaHeader, NavHeader, Section } from '@/components'
import { pageTitle } from '@/config/seo'
import { useTranslation } from '@/i18n'
import { messages } from '@/i18n/messages/common'
import { disclaimerMessages } from '@/i18n/messages/disclaimer'

const sections = [
  ['mentoringHeading', 'mentoring'],
  ['profilesHeading', 'profiles'],
  ['outcomesHeading', 'outcomes'],
  ['materialsHeading', 'materials'],
] as const

export default function Disclaimer(): JSX.Element {
  const { t } = useTranslation(disclaimerMessages)
  const { t: common } = useTranslation(messages)
  const title = common('disclaimer')

  return (
    <>
      <Head><title>{pageTitle(title)}</title></Head>
      <MetaHeader customTitle={title} customDescription={t('description')} />
      <NavHeader />
      <main>
        <Section className="border-b border-line bg-surface">
          <div className="mx-auto max-w-[720px] py-4 text-center sm:py-8">
            <h1 className="my-0 text-3xl sm:text-[40px]">{title}</h1>
          </div>
        </Section>
        <Section className="bg-white py-10 sm:py-12">
          <div className="prose mx-auto max-w-[720px] px-4 prose-h2:text-xl prose-a:text-brand-cobalt">
            <p>{t('intro')}</p>
            {sections.map(([heading, body]) => (
              <section key={heading}>
                <h2>{t(heading)}</h2>
                <p>{t(body)}</p>
              </section>
            ))}
            <h2>{t('questionsHeading')}</h2>
            <p>{t('questions')}{' '}<Link href="/feedback">{t('feedbackLink')}</Link>.</p>
            <p>{t('rights')}</p>
            <ul>
              <li><Link href="/terms">{common('terms')}</Link></li>
              <li><Link href="/privacy">{t('privacyLink')}</Link></li>
            </ul>
          </div>
        </Section>
      </main>
      <Footer />
    </>
  )
}