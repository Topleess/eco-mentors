import { useTranslation } from '@/i18n'
import { messages } from '@/i18n/messages/mentor'

import { useEffect, useRef, useState } from 'react'
import analytics from '@/lib/analytics'

interface ShareProfileCardProps {
  slug: string
}

/** Profile URL with share attribution (see docs/analytics-utm.md). */
function shareUrl(slug: string): string {
  return `${window.location.origin}/mentor/${slug}?utm_source=mentor-share&utm_medium=social&utm_campaign=profile-share`
}

export default function ShareProfileCard({ slug }: ShareProfileCardProps): JSX.Element {
  const { t } = useTranslation(messages)
  const [copied, setCopied] = useState(false)
  const copyResetTimer = useRef<ReturnType<typeof setTimeout> | undefined>(undefined)

  useEffect(() => () => clearTimeout(copyResetTimer.current), [])

  const handleCopy = async (): Promise<void> => {
    analytics.event(analytics.events.PROFILE_SHARE_CLICKED, { channel: 'copy-link' })
    try {
      await navigator.clipboard.writeText(shareUrl(slug))
      setCopied(true)
      clearTimeout(copyResetTimer.current)
      copyResetTimer.current = setTimeout(() => setCopied(false), 2000)
    } catch {
      // Clipboard unavailable (permissions/http) — fall back to a prompt.
      window.prompt(t('copyYourProfileLink'), shareUrl(slug))
    }
  }

  return (
    <button
      type="button"
      onClick={handleCopy}
      className="button-secondary px-4 py-2.5 text-[13px]"
      aria-live="polite"
    >
      {copied ? t('copied2') : t('copyLink')}
    </button>
  )
}
