import { translateLabel } from '@/i18n/labels'
import { useTranslation } from '@/i18n'
import { messages } from '@/i18n/messages/public-pages'
import Head from 'next/head'
import Link from 'next/link'
import { useEffect, useMemo, useState } from 'react'
import type { GetServerSideProps, InferGetServerSidePropsType } from 'next'
import type { FormEvent, ReactNode } from 'react'
import {
  MentorsFilters,
  MentorsList,
  MentorsSearch,
  MentorsSort,
  MetaHeader,
  NavHeader,
  Footer,
  sortMentors,
  useMentors,
} from '@/components'
import type { MentorsSortOption } from '@/components'
import HomeMentorIllustrations from '@/components/mentors/HomeMentorIllustrations'
import { getAllMentors } from '@/server/mentors-data'
import { toCatalogItem } from '@/server/mentor-projection'
import analytics from '@/lib/analytics'
import constants from '@/config/constants'
import { jsonLdScriptProps } from '@/lib/json-ld'
import { withSSRObservability } from '@/lib/with-ssr-observability'
import logger, { getTraceContext } from '@/lib/logger'
import type { MentorCatalogItem } from '@/types'

// CollectionPage node: references the sitewide WebSite/Organization nodes
// declared in _app.tsx by @id rather than re-declaring them. No ItemList
// here — this page renders only the first page of mentors, the full list
// lives on the /mentors directory page.
interface HomePageProps {
  [key: string]: unknown
  /**
   * Every visible mentor, projected to the card + filter + search fields. The
   * whole catalog has to be here — filters and search run client-side with no
   * round trip — so the projection is what keeps that affordable: 209 KB of
   * `__NEXT_DATA__` down to 168 KB at 287 mentors, and the saving scales with
   * the catalog. `/mentors` and `/mentors/[tag]` already projected; this page
   * shipped whole `MentorListItem`s.
   */
  pageMentors: MentorCatalogItem[]
}

const _getServerSideProps: GetServerSideProps<HomePageProps> = async (context) => {
  const allMentors = await getAllMentors({ onlyVisible: true, drop_long_fields: true })
  const pageMentors = allMentors.map(toCatalogItem)

  // The catalog is identical for every visitor and nothing here is
  // session-scoped, so a shared cache can serve it. Without this Next sends
  // `private, no-store` on every SSR response and the page is uncacheable.
  // `max-age=0` keeps browsers revalidating, so only the shared cache holds it
  // — the same shape sitemap.xml.ts uses, with a catalog-appropriate window.
  context.res.setHeader(
    'Cache-Control',
    'public, max-age=0, s-maxage=60, stale-while-revalidate=300'
  )

  logger.info('Index page rendered', {
    mentorCount: pageMentors.length,
    userAgent: context.req.headers['user-agent'],
    ...getTraceContext(),
  })

  return {
    props: {
      pageMentors,
    },
  }
}

export const getServerSideProps = withSSRObservability(_getServerSideProps, 'index')

/**
 * Rounded community-size phrasing for the hero copy: exact under 10,
 * otherwise rounded down ("140+", "5,200+") — never overstates.
 */
function roundedCountLabel(count: number, intlLocale: string): string {
  if (count < 10) return `${count}`
  const step = count >= 100 ? 100 : 10
  return `${(Math.floor(count / step) * step).toLocaleString(intlLocale)}+`
}

interface HowItWorksCardProps {
  glyph: ReactNode
  title: string
  /** Number prefix ("1 · ") is shown on desktop only, per the design. */
  step: number
  copy: string
  copyShort: string
}

/**
 * "How it works" card: geometric brand glyph + Schibsted title. Desktop:
 * stacked white card (radius 16). Mobile: compact horizontal row.
 * The glyph box is 40px on desktop so the three glyph shapes baseline-align.
 */
function HowItWorksCard({ glyph, title, step, copy, copyShort }: HowItWorksCardProps) {
  return (
    <div className="flex items-center gap-3.5 rounded-card border border-line bg-white p-4 sm:block sm:rounded-panel sm:p-[26px]">
      <div className="flex w-8 flex-none items-center justify-center sm:mb-4 sm:h-10 sm:w-10 sm:justify-start">
        {glyph}
      </div>

      <div>
        <div className="font-name text-sm font-bold text-ink sm:text-lg">
          <span className="hidden sm:inline">{step} · </span>
          {title}
        </div>
        <p className="my-0 mt-0.5 text-xs leading-[1.4] text-ink-soft sm:hidden">{copyShort}</p>
        <p className="my-0 mt-2 hidden text-sm leading-[1.55] text-ink-soft sm:block">{copy}</p>
      </div>
    </div>
  )
}

export default function Home({
  pageMentors,
}: InferGetServerSidePropsType<typeof getServerSideProps>): JSX.Element {
  const { t, locale, intlLocale } = useTranslation(messages)
const homeJsonLd: Record<string, unknown> = {
  '@context': 'https://schema.org',
  '@type': 'CollectionPage',
  inLanguage: locale,
  name: t('homeTitle'),
  description: t('homeDescription'),
  url: `${constants.BASE_URL}${locale === 'en' ? 'en/' : ''}`,
  isPartOf: { '@id': `${constants.BASE_URL}#website` },
  about: { '@id': `${constants.BASE_URL}#organization` },
}


  const [sort, setSort] = useState<MentorsSortOption>('relevance')

  // Sort the whole catalog before useMentors paginates it — sorting the
  // already-sliced page instead only reorders whichever mentors happened to
  // load first (pageMentors arrives in a randomized `sort_order`), so a
  // mentor outside that first batch could never surface under "Most
  // sessions" regardless of their actual count.
  const sortedPageMentors = useMemo(() => sortMentors(pageMentors, sort), [pageMentors, sort])

  const [
    mentors,
    searchInput,
    hasMoreMentors,
    setSearchInput,
    showMoreMentors,
    appliedFilters,
    filteredCount,
  ] = useMentors(sortedPageMentors)

  useEffect(() => {
    analytics.event(analytics.events.HOME_PAGE_VIEWED)
  }, [])

  const handleShowMoreMentors = (): void => {
    analytics.event(analytics.events.MENTORS_LIST_LOAD_MORE_CLICKED, {
      visible_count: mentors.length,
      total_count: pageMentors.length,
      active_filters_count: appliedFilters.count(),
    })
    showMoreMentors()
  }

  const scrollToList = (event: FormEvent<HTMLFormElement>): void => {
    event.preventDefault()
    document.getElementById('catalog-heading')?.focus({ preventScroll: true })
    document.getElementById('list')?.scrollIntoView?.({ behavior: window.matchMedia?.('(prefers-reduced-motion: reduce)').matches ? 'instant' : 'smooth' })
  }

  const countLabel = roundedCountLabel(pageMentors.length, intlLocale)

  const activeFilterLabel = [...appliedFilters.category.values, ...appliedFilters.tags.values]
    .map((value) => translateLabel(locale, value)).join(' · ') || null

  return (
    <>
      <Head>
        <title>{t('homeTitle')}</title>

        <script {...jsonLdScriptProps(homeJsonLd)} />
      </Head>

      <MetaHeader customTitle={t('homeTitle')} customDescription={t('homeDescription')} />

      <NavHeader />

      <main>
        {/* ── Hero ─────────────────────────────────────────────────────── */}
        <section data-section="header" className="border-b border-line bg-surface">
          <div className="relative isolate mx-auto max-w-[1520px] px-5 pb-4 pt-6 sm:px-8 sm:pt-8 lg:px-12 lg:pb-9 lg:pt-9 xl:pb-10 xl:pt-10">
            <div aria-hidden="true" className="pointer-events-none absolute inset-0 -z-10 bg-[radial-gradient(ellipse_at_50%_10%,#fff_0%,transparent_78%)]" />
            <div className="relative z-10 mx-auto max-w-[680px] text-center lg:w-[60%]">
              <p className="my-0 inline-flex items-center gap-2 rounded-full border border-line bg-white px-3 py-1.5 text-[11px] font-bold uppercase tracking-[0.11em] text-brand-cobalt sm:px-4 sm:text-xs">
                <span aria-hidden="true" className="h-2 w-2 rounded-full bg-brand-cobalt" />
                {t('homeHeroEyebrow')}
              </p>
              <h1 className="mx-auto mb-0 mt-3.5 max-w-[15ch] text-balance text-[clamp(2.1rem,4.5vw,4.5rem)] leading-[1.02] tracking-[-0.055em] sm:mt-5">
                {t('heroHeadline')}
              </h1>
              <p className="mx-auto mb-0 mt-2.5 max-w-[470px] text-balance text-sm leading-relaxed text-ink-soft sm:mt-3 sm:text-base">
                {t('heroDescription')}
              </p>

              <form
                role="search"
                aria-label={t('homeSearchLabel')}
                onSubmit={scrollToList}
                className="mx-auto mt-4 grid max-w-[590px] gap-1.5 rounded-panel border border-line bg-white p-1.5 shadow-card-hover min-[460px]:grid-cols-[minmax(0,1fr)_auto] sm:mt-6"
              >
                <MentorsSearch value={searchInput} onChange={setSearchInput} />
                <button type="submit" className="button min-h-11 whitespace-nowrap px-5 text-sm sm:px-6">
                  {t('findAMentor')}
                </button>
              </form>

              <p className="mb-0 mt-3.5 flex flex-wrap items-center justify-center gap-x-4 gap-y-1 text-xs font-medium text-ink-mute sm:mt-4 sm:text-sm">
                {[t('noAccountNeeded'), t('manyMentorsFree')].map((label) => (
                  <span key={label} className="inline-flex items-center gap-1.5">
                    <svg aria-hidden="true" className="h-4 w-4 flex-none text-brand-cobalt" viewBox="0 0 16 16" fill="none">
                      <path d="m3.5 8 3 3 6-6" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round" />
                    </svg>
                    {label}
                  </span>
                ))}
              </p>
            </div>
            <HomeMentorIllustrations />
          </div>
        </section>

        {/* ── Catalog: filters + results meta + grid ───────────────────── */}
        <section
          id="list"
          data-section="list"
          aria-labelledby="catalog-heading"
          className="mx-auto max-w-[1520px] scroll-mt-28 px-5 pt-6 sm:px-8 sm:pt-8 lg:px-16"
        >
          <div className="mb-3 sm:mb-4">
            <h2 id="catalog-heading" tabIndex={-1} className="m-0 text-2xl sm:text-[34px]">{t('homeCatalogHeading')}</h2>
            <p className="mb-0 mt-1.5 text-sm text-ink-soft">{t('homeFilterLabel')}</p>
          </div>
          <div className="border-y border-line py-3 sm:py-3.5">
            <MentorsFilters appliedFilters={appliedFilters} mentors={pageMentors} />
          </div>

          <div className="flex flex-wrap items-center justify-between gap-x-4 gap-y-1 pb-3 pt-3 sm:pb-4 sm:pt-4">
            <span className="text-sm font-semibold text-ink-soft" aria-live="polite">
              {t('mentorCount', { count: filteredCount })}
              {activeFilterLabel && <span className="text-brand-cobalt"> · {activeFilterLabel}</span>}
            </span>
            <MentorsSort value={sort} onChange={setSort} />
          </div>

          <div className="pb-6 sm:pb-11">
            <MentorsList
              mentors={mentors}
              hasMore={hasMoreMentors}
              onClickMore={handleShowMoreMentors}
            />
          </div>
        </section>

        {/* ── How it works + the mission behind it ─────────────────────── */}
        <section
          data-section="howitworks"
          className="border-t border-line bg-surface px-5 py-7 sm:px-8 sm:py-14 lg:px-16"
        >
          <h2 className="mb-[18px] text-2xl leading-none sm:mb-[34px] sm:text-[34px]">
            {t('howItWorks')}</h2>

          <div className="grid gap-2.5 sm:grid-cols-3 sm:gap-7">
            <HowItWorksCard
              step={1}
              title={t('browseFreely')}
              glyph={
                <div className="h-[26px] w-[26px] rounded-full border-4 border-brand-navy sm:h-10 sm:w-10 sm:border-[5px]" />
              }
              copy={t('browseMentorsCopy', { count: countLabel })}
              copyShort={t('noAccountNeeded2')}
            />

            <HowItWorksCard
              step={2}
              title={t('sendARequest')}
              glyph={
                <div className="h-1.5 w-6 origin-left -rotate-[35deg] rounded-full bg-brand-cobalt sm:h-2 sm:w-10" />
              }
              copy={t('tellTheMentorWhatYouWantTo')}
              copyShort={t('mentorsReplyByEmail')}
            />

            <HowItWorksCard
              step={3}
              title={t('meetGrow')}
              glyph={<div className="h-3 w-3 rounded-full bg-brand-mint sm:h-4 sm:w-4" />}
              copy={t('agreeOnFormatAndPriceTogetherMany')}
              copyShort={t('zeroCommissionEver')}
            />
          </div>

          {/* The mission behind the mechanics, in one breath (full story: /about). */}
          <p className="my-0 mt-5 max-w-[760px] text-sm leading-[1.6] text-ink-soft sm:mt-8 sm:text-[15px]">
            <span className="font-semibold text-ink">{t('builtOnCommunity')}</span> {t('noAdsNoCommissionNoPremiumTier')}{' '}
            <Link href="/about" className="whitespace-nowrap font-semibold text-brand-cobalt">
              {t('readTheFullStory')}</Link>
          </p>
        </section>

        {/* ── Become a mentor: the page said nothing to practitioners ───── */}
        <section
          data-section="bementor"
          className="border-t border-line bg-white px-5 py-8 text-center sm:px-8 sm:py-14 lg:px-16"
        >
          <h2 className="my-0 text-2xl leading-none sm:text-[34px]">
            {t('beenThere')}{' '}<span className="text-brand-cobalt">{t('passItOn')}</span>
          </h2>
          <p className="mx-auto mb-0 mt-2.5 max-w-[520px] text-sm leading-[1.55] text-ink-soft sm:mt-4 sm:text-[15px] sm:leading-[1.6]">
            {t('shareWhatYouKnowOneOnOne')}</p>
          <div className="mt-5 flex flex-col items-center justify-center gap-2.5 sm:mt-7 sm:flex-row">
            <Link href="/bementor" className="button px-[30px] py-[15px] text-[15px]">
              {t('becomeAMentor')}</Link>
            <Link href="/faq#mentors" className="button-ghost px-[26px] py-[15px] text-[15px]">
              {t('readTheMentorFaq')}</Link>
          </div>
        </section>

      </main>

      <Footer />
    </>
  )
}
