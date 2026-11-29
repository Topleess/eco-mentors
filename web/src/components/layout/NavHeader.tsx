import { useState } from 'react'
import { useTranslation } from '@/i18n'
import { messages } from '@/i18n/messages/common'
import LanguageSwitcher from './LanguageSwitcher'
import classNames from 'classnames'
import Link from 'next/link'
import BrandLogo from '@/components/brand/BrandLogo'

/** Two-line identity; font is inherited from the shared Inter stack. */
export function Wordmark({ compact = false }: { compact?: boolean }): JSX.Element {
  return <span className={classNames('font-sans font-normal leading-[1.18] tracking-[-0.025em]', compact ? 'text-[15px]' : 'text-[18px]')}><span className="block">Лаборатория</span><span className="block">ЭкоКарьеры</span></span>
}

interface NavHeaderProps {
  className?: string
  /**
   * Contextual left-pointing link shown instead of the default nav items
   * (e.g. "← Back to mentors" on the mentor profile page).
   */
  backLink?: { href: string; label: string }
}

export default function NavHeader({ className, backLink }: NavHeaderProps): JSX.Element {
  const [open, setOpen] = useState(false)
  const { t } = useTranslation(messages)
  const links = [
    { href: '/about', label: t('about') },
    { href: '/vacancies', label: t('vacancies') },
    { href: '/research', label: t('research') },
    { href: '/mentor/login', label: t('login') },
    { href: '/bementor', label: t('becomeMentor') },
  ]

  return (
    <header className={classNames('sticky top-0 z-40 border-b border-line bg-white', className)}>
      <div className="flex items-center justify-between gap-3 px-5 py-4 sm:px-8 sm:py-5 lg:px-16">
        <Link href="/" aria-label="Лаборатория ЭкоКарьеры" className="mr-auto shrink-0">
          <BrandLogo />
        </Link>

        {/* Desktop and mobile use the same ordered destinations. */}
        <nav className="hidden items-center gap-5 xl:flex">
          {backLink ? (
            <Link href={backLink.href} className="text-sm font-semibold text-brand-cobalt">← {backLink.label}</Link>
          ) : links.slice(0, -1).map(link => (
            <Link key={link.href} href={link.href} className="inline-flex min-h-11 items-center whitespace-nowrap text-sm font-semibold text-ink hover:text-brand-cobalt">{link.label}</Link>
          ))}
          <Link href="/bementor" className="button whitespace-nowrap">{t('becomeMentor')}</Link>
          <LanguageSwitcher />
        </nav>

        {/* mobile hamburger */}
        <button
          type="button"
          aria-label={open ? t('closeMenu') : t('openMenu')}
          aria-expanded={open}
          aria-controls="site-mobile-navigation"
          onClick={() => setOpen(!open)}
          className="flex h-11 w-11 flex-col items-center justify-center gap-[5px] xl:hidden"
        >
          <span
            className={classNames(
              'h-0.5 w-5 rounded-full bg-ink transition-transform duration-180',
              open && 'translate-y-[7px] rotate-45',
            )}
          />
          <span
            className={classNames(
              'h-0.5 w-5 rounded-full bg-ink transition-opacity duration-120',
              open && 'opacity-0',
            )}
          />
          <span
            className={classNames(
              'h-0.5 w-5 rounded-full bg-ink transition-transform duration-180',
              open && '-translate-y-[7px] -rotate-45',
            )}
          />
        </button>
      </div>

      {/* mobile menu */}
      {open && (
        <nav id="site-mobile-navigation" className="flex max-h-[calc(100dvh-5rem)] animate-dropdown-in flex-col gap-1 overflow-y-auto border-t border-line px-5 py-4 xl:hidden">
          {backLink && (
            <Link
              href={backLink.href}
              className="rounded-field px-3 py-3 text-sm font-semibold text-brand-cobalt"
              onClick={() => setOpen(false)}
            >
              ← {backLink.label}
            </Link>
          )}
          {links.map(link => (
            <Link key={link.href} href={link.href} onClick={() => setOpen(false)} className={link.href === '/bementor' ? 'button mt-2' : 'flex min-h-11 items-center rounded-field px-3 py-3 text-sm font-semibold text-ink hover:bg-surface'}>{link.label}</Link>
          ))}
          <div className="px-3 py-2"><LanguageSwitcher /></div>
        </nav>
      )}
    </header>
  )
}
