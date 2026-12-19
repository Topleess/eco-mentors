import Head from 'next/head'
import { Footer, MetaHeader, NavHeader } from '@/components'
import { useTranslation } from '@/i18n'
import { messages } from '@/i18n/messages/common'
import { pageTitle } from '@/config/seo'

export default function Donate(): JSX.Element {
  const { locale } = useTranslation(messages)
  const en = locale === 'en'
  const title = en ? 'Support the project' : 'Поддержать проект'
  return (
    <>
      <Head><title>{pageTitle(title)}</title></Head>
      <MetaHeader customTitle={title} />
      <NavHeader />
      <main>
        <section className="border-b border-line bg-surface px-5 py-16 text-center sm:py-24">
          <div className="mx-auto max-w-[620px]">
            <h1 className="my-0 text-3xl sm:text-[40px]">{title}</h1>
            <p className="mb-0 mt-6 text-[16px] leading-relaxed text-ink-soft">{en ? 'Eco Mentors connects people who want to share experience in ecology and sustainable development.' : 'Eco Mentors объединяет людей, которые хотят делиться опытом в сфере экологии и устойчивого развития.'}</p>
            <p className="mb-0 mt-4 text-[16px] leading-relaxed text-ink-soft">{en ? 'You can support the project with a voluntary donation.' : 'Вы можете поддержать проект добровольным пожертвованием.'}</p>
          </div>
        </section>
        <section className="px-5 py-14 text-center sm:py-20">
          <h2 className="my-0 text-2xl sm:text-3xl">{en ? 'How to support' : 'Как поддержать'}</h2>
          <a href="https://pay.cloudtips.ru/p/68b88af6" target="_blank" rel="noopener noreferrer" aria-label={en ? 'Support via CloudTips' : 'Поддержать на CloudTips'} style={{ aspectRatio: '1 / 1' }} className="mx-auto mt-8 flex w-full max-w-[240px] flex-col items-center justify-center gap-5 rounded-panel border border-line bg-surface p-6 text-brand-cobalt transition hover:border-brand-cobalt focus-visible:outline focus-visible:outline-2 focus-visible:outline-offset-4 focus-visible:outline-brand-cobalt">
            <img src="/images/cloudtips-logo.svg" alt="CloudTips" className="h-auto w-full max-w-[176px]" />
            <span className="text-[15px] font-medium">{en ? 'Support via CloudTips' : 'Поддержать на CloudTips'}</span>
          </a>
        </section>
      </main>
      <Footer />
    </>
  )
}
