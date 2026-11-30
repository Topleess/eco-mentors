import Image from 'next/image'
import classNames from 'classnames'
import { useState } from 'react'
import { imageLoader, updatedAtToVersion } from '@/lib/image-loader'
import { mentorInitialsClass, mentorPastelGradClass } from '@/lib/mentor-pastel'
import type { MentorBase } from '@/types'

/** First letters of the first two name words, e.g. "Ingrid Johansson" -> "IJ". */
export function mentorInitials(name: string): string {
  return name
    .split(/\s+/)
    .filter(Boolean)
    .slice(0, 2)
    .map((word) => word[0].toUpperCase())
    .join('')
}

interface MentorPortraitProps {
  mentor: Pick<
    MentorBase,
    'mentorId' | 'slug' | 'name' | 'job' | 'workplace' | 'photoStyle' | 'updatedAt'
  >
  /** Image quality passed to the storage loader. */
  quality?: 'small' | 'large' | 'full'
  /** `sizes` for next/image. */
  sizes?: string
  priority?: boolean
  /** Wrapper classes — must set a height (e.g. 'h-[310px]'). */
  className?: string
  /** Insets for a panel with its own overlaid controls. */
  photoInsetClassName?: string
  imageFit?: 'contain' | 'cover'
  /** Size of the photo box inside the pastel block ('hero' treatment). */
  heroBoxClassName?: string
  /** Size of the photo box inside the pastel block ('frame' treatment). */
  frameBoxClassName?: string
  /** Size/type classes for the initials fallback circle. */
  initialsClassName?: string
}

export default function MentorPortrait({
  mentor,
  quality = 'large',
  sizes = '320px',
  priority = false,
  className,
  photoInsetClassName = 'inset-2',
  imageFit = 'contain',
  heroBoxClassName,
  frameBoxClassName,
  initialsClassName = 'h-[84px] w-[84px] text-3xl',
}: MentorPortraitProps): JSX.Element {
  const [photoFailed, setPhotoFailed] = useState(false)
  // Images are keyed by the immutable mentor UUID, not the slug — usernames
  // are user-changeable and must not orphan photos.
  const src = imageLoader({
    src: mentor.mentorId,
    quality,
    version: updatedAtToVersion(mentor.updatedAt),
  })
  // Descriptive alt for screen readers + Google Images (the subject is a person).
  const photoAlt = `${mentor.name} — ${mentor.job} at ${mentor.workplace}`
  const customBoxClass = mentor.photoStyle === 'hero' ? heroBoxClassName : frameBoxClassName

  return (
    <div
      className={classNames(
        'relative overflow-hidden',
        mentorPastelGradClass(mentor.slug),
        className
      )}
    >
      {photoFailed ? (
        <div className="flex h-full items-center justify-center">
          <div
            aria-hidden="true"
            className={classNames(
              'flex items-center justify-center rounded-full font-name font-bold text-white',
              mentorInitialsClass(mentor.slug),
              initialsClassName
            )}
          >
            {mentorInitials(mentor.name)}
          </div>
        </div>
      ) : (
        <div className={classNames(
          'absolute',
          customBoxClass ? ['bottom-0 left-1/2 -translate-x-1/2', customBoxClass] : photoInsetClassName
        )}>
          <Image
            src={src}
            alt={photoAlt}
            fill
            sizes={sizes}
            priority={priority}
            unoptimized
            onError={() => setPhotoFailed(true)}
            style={{ objectFit: imageFit }}
          />
        </div>
      )}
    </div>
  )
}
