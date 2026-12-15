import { useState } from 'react'
import { FormSelect } from '@/components/forms/FormSelect'
import { useRouter } from 'next/compat/router'
import { useTranslation } from '@/i18n'
import { messages } from '@/i18n/messages/common'
import type { Locale } from '@/i18n/core'

export default function LanguageSwitcher(): JSX.Element | null {
  const router = useRouter()
  const { t, locale } = useTranslation(messages)
  const [pending, setPending] = useState(false)
  const [error, setError] = useState(false)
  if (!router) return null

  async function changeLanguage(next: Locale): Promise<void> {
    if (!router || next === locale) return
    setPending(true)
    setError(false)
    try {
      const changed = await router.replace({ pathname: router.pathname, query: router.query }, router.asPath, { locale: next, shallow: true, scroll: false })
      if (changed === false) return
      document.cookie = `NEXT_LOCALE=${next}; Path=/; Max-Age=31536000; SameSite=Lax${window.location.protocol === 'https:' ? '; Secure' : ''}`
    } catch {
      setError(true)
    } finally {
      setPending(false)
    }
  }

  return (
    <div className="inline-flex shrink-0 flex-col gap-1">
      <FormSelect
        label={t('language')}
        value={locale}
        disabled={pending}
        onChange={(value) => void changeLanguage(value as Locale)}
        options={[{ value: 'ru', label: 'RU' }, { value: 'en', label: 'EN' }]}
        compact
      />
      {error && <span role="alert" className="max-w-40 text-xs text-danger">{t('languageFailed')}</span>}
    </div>
  )
}
