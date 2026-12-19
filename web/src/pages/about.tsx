import { useTranslation } from '@/i18n'
import { SOURCE_REPOSITORY_URL } from '@/config/source'
import { messages } from '@/i18n/messages/public-pages'
import Head from 'next/head'
import Link from 'next/link'
import { Footer, MetaHeader, NavHeader, Section } from '@/components'
import { pageTitle } from '@/config/seo'

/** Manifesto section: display heading + quiet body copy. */
function Block({ title, children }: { title: string; children: React.ReactNode }): JSX.Element {
  return (
    <section className="mt-10 first:mt-0 sm:mt-12">
      <h2 className="my-0 text-xl sm:text-2xl">{title}</h2>
      <div className="mt-3 flex flex-col gap-3 text-[15px] leading-[1.65] text-ink-soft [&_a]:font-medium [&_a]:text-brand-cobalt [&_a]:underline [&_a]:decoration-brand-cobalt/30 [&_a]:underline-offset-2 [&_a:hover]:decoration-brand-cobalt">
        {children}
      </div>
    </section>
  )
}

export default function About(): JSX.Element {
  const { t, locale } = useTranslation(messages)
  const title = pageTitle(t('aboutPageTitle'))

  return (
    <>
      <Head>
        <title>{title}</title>
      </Head>

      <MetaHeader customTitle={t('aboutOpenmentor')} />

      <NavHeader />

      <Section className="border-b border-line bg-surface" id="header">
        <div className="mx-auto max-w-[720px] py-4 text-center sm:py-8">
          <p className="meta-mono my-0 text-ink-mute">{locale === 'en' ? 'eco-mentors · About' : 'eco-mentors · О проекте'}</p>
          <h1 className="my-0 mt-3 text-3xl sm:text-[40px]">
            {t('peopleHelpingPeople')} <span className="text-brand-cobalt">{t('grow')}</span>
          </h1>
          <p className="mb-0 mt-3 text-[15px] text-ink-soft">{t('whatOpenmentorIsWhyItSFree')}</p>
        </div>
      </Section>

      <main className="mx-auto w-full max-w-[720px] px-5 pb-16 pt-8 sm:pb-24 sm:pt-12">
        <Block title={t('aboutProjectHeading')}>
          <p className="my-0">{locale === 'en' ? 'The EcoMentors platform is a space for career development in ecology: it helps specialists of all ages navigate professions, see real opportunities and build their professional path.' : 'Платформа EcoMentors — пространство для карьерного развития в экологической сфере: она помогает специалистам любого возраста сориентироваться в профессиях, увидеть реальные возможности и выстроить свой профессиональный путь.'}{' '}{locale === 'en' ? 'The platform is an integral part of the EcoCareer Laboratory project, which brings together different tools for supporting environmental specialists and makes development in the field clear and accessible.' : 'Платформа органично входит в проект «Лаборатория ЭкоКарьеры», который объединяет разные инструменты поддержки экоспециалистов и делает развитие в отрасли понятным и доступным.'}</p>
          <p className="my-0">{locale === 'en' ? 'The project offers the following resources:' : 'В рамках проекта доступны такие ресурсы:'}</p>
          <p className="my-0">• <a href="https://ecocareerguide.ru/" target="_blank" rel="noopener noreferrer">{locale === 'en' ? 'Guide to environmental professions' : 'Гайд по экологическим профессиям'}</a>{locale === 'en' ? ' — a website with structured information about areas and branches of the field: it helps explain which professions exist, how they differ and what skills they require.' : ' — сайт со структурированной информацией о направлениях и ответвлениях сферы: он помогает разобраться, какие профессии существуют, чем они отличаются и какие навыки для них нужны.'}</p>
          <p className="my-0">• <a href="https://t.me/EcoCartaMsk" target="_blank" rel="noopener noreferrer">{locale === 'en' ? 'EcoCareer Laboratory Telegram channel' : 'Telegram‑канал «Лаборатория ЭкоКарьеры»'}</a>{locale === 'en' ? ' — it publishes weekly vacancy roundups by industry, news and important labor market trends, as well as EcoCareer Advice with practical recommendations for developing skills and managing your career path.' : ' — в нём публикуют еженедельные подборки вакансий по отраслям, новости и важные тренды рынка труда, а также рубрику «Советы экокарьеры» с практическими рекомендациями по развитию компетенций и управлению карьерным маршрутом.'}</p>
          <p className="my-0">• <a href="https://rutube.ru/video/e1b2aea3244dca0f496f12531c4cab7c/" target="_blank" rel="noopener noreferrer">{locale === 'en' ? 'Recordings of meetings with experts' : 'Видеозаписи встреч с экспертами'}</a>{locale === 'en' ? ' — specialists share their career stories: these materials provide real-life context and show how actual career paths in ecology take shape.' : ' — истории специалистов об их карьерном пути: такие материалы дают живой контекст и показывают, как строятся реальные траектории в экологии.'}</p>
          <p className="my-0"><Link href="/donate">{locale === 'en' ? 'Support the project' : 'Поддержать проект'}</Link></p>
          <p className="my-0">{locale === 'en' ? 'All these tools complement one another: they help you find suitable opportunities, learn from professionals and make informed decisions about your development, as well as obtain information.' : 'Все эти инструменты дополняют друг друга: с их помощью можно не только получать информацию, но и находить подходящие возможности, учиться на опыте профессионалов и принимать взвешенные решения о своём развитии.'}{' '}{locale === 'en' ? 'You can use all the project resources freely — they were created to make career paths in ecology more transparent and manageable.' : 'Вы можете свободно пользоваться всеми ресурсами проекта — они созданы, чтобы сделать карьерный путь в экологической сфере более прозрачным и управляемым.'}</p>
        </Block>

        <Block title={t('openByNature')}>
          <p className="my-0">{t('sourceAttribution')} <a href={SOURCE_REPOSITORY_URL} target="_blank" rel="noopener noreferrer">{t('openSource')}</a>.</p>
        </Block>


        {/* ── CTA band ─────────────────────────────────────────────────── */}
        <div className="mt-12 flex flex-col items-center gap-3 rounded-panel bg-pastel-sky-grad px-5 py-7 text-center sm:mt-14 sm:px-8 sm:py-9">
          <h2 className="my-0 text-xl sm:text-2xl">{t('meetSomeoneWhoSBeenThere')}</h2>
          <div className="mt-2 flex flex-col gap-2.5 sm:flex-row">
            <Link href="/" className="button px-[26px] py-[13px] text-[15px]">
              {t('findAMentor')}
            </Link>
            <Link href="/bementor" className="button-secondary px-[26px] py-[13px] text-[15px]">
              {t('becomeAMentor')}
            </Link>
          </div>
        </div>
      </main>

      <Footer />
    </>
  )
}
