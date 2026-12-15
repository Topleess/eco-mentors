import '../styles/brand-tokens.css'
import '../styles/design-tokens.css'
import '../styles/globals.css'
import '@fortawesome/fontawesome-svg-core/styles.css'
import { useEffect } from 'react'
import { I18nProvider } from '@/i18n'
import { createTranslator, normalizeLocale } from '@/i18n/core'
import { messages } from '@/i18n/messages/common'
import Head from 'next/head'
import { useRouter } from 'next/router'
import { Inter } from 'next/font/google'
import TagManager from 'react-gtm-module'
import { CookieConsentBanner } from '@/components'
import constants from '@/config/constants'
import { SOURCE_REPOSITORY_URL } from '@/config/source'
import seo from '@/config/seo'
import { jsonLdScriptProps } from '@/lib/json-ld'
import { onAnalyticsConsentGranted } from '@/lib/consent'
import { initializeFaro, trackRouteChange } from '@/lib/faro'
import { initializePostHog } from '@/lib/posthog'
import { resolveProvider } from '@/lib/analytics'
import { initializeUmami, trackUmamiPageview } from '@/lib/umami'
import type { AppProps } from 'next/app'

// Sitewide entity graph (JSON-LD), rendered on every page via this layout.
// @id anchors let other structured data (e.g. mentor profile schemas) point
// back at the same Organization/WebSite nodes instead of re-declaring them.
const organizationId = `${constants.BASE_URL}#organization`
const websiteId = `${constants.BASE_URL}#website`

const siteJsonLd: Record<string, unknown> = {
  '@context': 'https://schema.org',
  '@graph': [
    {
      '@type': 'Organization',
      '@id': organizationId,
      name: 'eco-mentors',
      url: constants.BASE_URL,
      description: seo.description,
      sameAs: [SOURCE_REPOSITORY_URL],
    },
    {
      '@type': 'WebSite',
      '@id': websiteId,
      name: 'eco-mentors',
      url: constants.BASE_URL,
      publisher: { '@id': organizationId },
      inLanguage: 'en',
      // No SearchAction/sitelinks searchbox: catalog search is client-side
      // React state with no URL query parameter, so there is no working
      // query template to declare.
    },
  ],
}

// Self-hosted via next/font (no external stylesheet request). The CSS
// variable is consumed by the Tailwind `font-sans` stack; a :root fallback
// for --font-inter lives in globals.css for content portaled outside the
// app wrapper.
const inter = Inter({
  subsets: ['latin', 'cyrillic'],
  display: 'swap',
  variable: '--font-inter',
})

// Initialize observability on client-side only (outside component to run once).
// Faro is operational error/performance monitoring (legitimate interest) and is
// not consent-gated; product analytics below are.
const staffEmailConfirmationPage = /(?:^|\/)admin\/staff\/confirm-email\/?$/
if (typeof window !== 'undefined' && !staffEmailConfirmationPage.test(window.location.pathname)) {
  initializeFaro()
}

let analyticsInitialized = false

// Product analytics (PostHog + GTM, which loads GA) initialize only
// after the user accepts analytics cookies in the consent banner.
function initializeAnalytics(): void {
  const provider = resolveProvider()
  if (provider === 'umami') {
    initializeUmami()
    return
  }
  if (provider === 'none') return
  if (analyticsInitialized) return
  analyticsInitialized = true

  initializePostHog()
  // Mixpanel tag must also be removed in the GTM console (GTM-NBGRPCZ) —
  // code cannot control container contents.
  TagManager.initialize({ gtmId: 'GTM-5GLW4WPS' })
}

function MyApp({ Component, pageProps }: AppProps): JSX.Element {
  const router = useRouter()
  const sensitiveRoute = staffEmailConfirmationPage.test(router.pathname)
  const locale = normalizeLocale(router.locale)
  const t = createTranslator(locale, messages)
  const localizedSiteJsonLd = {
    ...siteJsonLd,
    '@graph': (siteJsonLd['@graph'] as Record<string, unknown>[]).map((node) => ({
      ...node,
      ...(node['@type'] === 'WebSite'
        ? { inLanguage: locale }
        : { description: t('seoDescription') }),
    })),
  }

  useEffect(() => {
    document.documentElement.lang = locale
  }, [locale])

  useEffect(() => {
    // Runs immediately if consent was already given, or retroactively (without
    // a page reload) when the user accepts the banner. Never runs on decline.
    if (sensitiveRoute) return
    return onAnalyticsConsentGranted(initializeAnalytics)
  }, [sensitiveRoute])

  useEffect(() => {
    // Faro only instruments the initial hard load — track SPA navigations
    // (client-side route changes) as view updates + route_change events.
    // trackRouteChange is a no-op when Faro is not initialized.
    const handleRouteChangeComplete = (url: string): void => {
      if (staffEmailConfirmationPage.test(url.split(/[?#]/, 1)[0])) return
      trackRouteChange(url)
      if (resolveProvider() === 'umami') {
        initializeUmami()
        trackUmamiPageview(url)
      }
    }

    router.events.on('routeChangeComplete', handleRouteChangeComplete)
    return () => {
      router.events.off('routeChangeComplete', handleRouteChangeComplete)
    }
  }, [router.events])

  return (
    <I18nProvider locale={locale}>
      <div
        className={`${inter.variable} flex min-h-screen flex-col font-sans`}
      >
        <style>{`
          :root { --font-inter: ${inter.style.fontFamily}; }
        `}</style>
        <Head>
          <script {...jsonLdScriptProps(localizedSiteJsonLd)} />
        </Head>
        <Component {...pageProps} />
        <CookieConsentBanner />
      </div>
    </I18nProvider>
  )
}

export default MyApp
