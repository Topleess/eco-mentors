import { specializationOptionGroups, translateLabel } from '@/i18n/labels'
import { useTranslation } from '@/i18n'
import { messages } from '@/i18n/messages/forms'
import Select, { type MultiValue } from 'react-select'
import Image from 'next/image'
import { useForm, Controller } from 'react-hook-form'
import Wysiwyg from './Wysiwyg'
import { FormSelect } from '@/components/forms/FormSelect'
import { tagSelectStyles, type TagOption } from './tagSelectStyles'
import filters from '@/config/filters'
import { MAX_IMAGE_FILE_BYTES, MAX_IMAGE_FILE_LABEL } from '@/config/uploads'
import { FontAwesomeIcon } from '@fortawesome/react-fontawesome'
import { faCircleNotch, faQuestionCircle } from '@fortawesome/free-solid-svg-icons'
import { Tooltip } from 'react-tooltip'
import { useState, useRef, type ChangeEvent } from 'react'
import { updatedAtToVersion } from '@/lib/image-loader'
import { isValidCalendarUrl } from '@/lib/safe-url'
import type { MentorWithSecureFields } from '@/types'

interface ProfileFormData {
  name: string
  job: string
  workplace: string
  experience: string
  price: string
  tags: string[]
  about: string
  description: string
  competencies: string
  calendarUrl?: string
}

type ProfileFormValues = Omit<ProfileFormData, 'price'>

interface ImageUploadData {
  image: string
  fileName: string
  contentType: string
}

type ImageUploadStatus = 'idle' | 'loading' | 'success' | 'error'

interface ProfileFormProps {
  mentor: MentorWithSecureFields
  isLoading: boolean
  isError: boolean
  onSubmit: (data: ProfileFormData) => void
  onImageUpload: (data: ImageUploadData, onSuccess: () => void) => void
  imageUploadStatus: ImageUploadStatus
  tempImagePreview: string | null
}

// Convert string array to option array for react-select
const tagsToOptions = (tags: string[], locale: 'ru' | 'en'): TagOption[] =>
  tags.map((tag) => ({ value: tag, label: translateLabel(locale, tag) }))

type SelectOption = [value: string, label: string]

/**
 * `experience` is a TEXT column while this select offers only a few
 * suggestions. An uncontrolled <select> whose defaultValue matches no <option>
 * reports the FIRST option instead, which rewrote a stored "15 years" to "2-5"
 * on any save — so keep the stored value as an option of its own and it
 * round-trips untouched (D44).
 *
 * `price` used this too, and no longer needs to: PriceField has no "first
 * option" to fall into, and an unparseable stored price leaves it unselected
 * rather than silently becoming a real one (D87).
 */
function withStoredOption(
  options: SelectOption[],
  stored: string | null | undefined,
  placeholder: string
): SelectOption[] {
  const value = stored ?? ''
  if (options.some(([optionValue]) => optionValue === value)) return options
  // An unset column becomes a placeholder the (required) field rejects, rather
  // than saving whichever suggestion happens to be listed first.
  return [[value, value || placeholder], ...options]
}

export default function ProfileForm({
  mentor,
  isLoading,
  isError,
  onSubmit,
  onImageUpload,
  imageUploadStatus,
  tempImagePreview,
}: ProfileFormProps): JSX.Element {
  const { t, locale } = useTranslation(messages)
  const {
    control,
    register,
    handleSubmit,
    formState: { errors },
  } = useForm<ProfileFormValues>()

  const [photoFailed, setPhotoFailed] = useState(false)
  const [selectedImage, setSelectedImage] = useState<File | null>(null)
  const [imagePreview, setImagePreview] = useState<string | null>(null)
  const [imageError, setImageError] = useState<keyof typeof messages | ''>('')
  const fileInputRef = useRef<HTMLInputElement>(null)

  const experienceOptions = withStoredOption(
    Object.entries(filters.experience).map(([label, value]): SelectOption => [value, translateLabel(locale, label)]),
    mentor.experience,
    t('chooseOne')
  )
  const MAX_TAGS = 5

  const handleImageChange = (e: ChangeEvent<HTMLInputElement>): void => {
    const file = e.target.files?.[0]
    setImageError('') // Clear any previous errors

    if (!file) return

    // Validate file type
    const allowedTypes = ['image/jpeg', 'image/jpg', 'image/png', 'image/webp']
    if (!allowedTypes.includes(file.type)) {
      setImageError('imageTypeError')
      return
    }

    // The limit is the RAW file; the request that carries it is ~4/3 bigger
    // because the photo goes out base64-encoded inside JSON. See config/uploads.
    if (file.size > MAX_IMAGE_FILE_BYTES) {
      setImageError('imageSizeError')
      return
    }

    setSelectedImage(file)

    // Create preview
    const reader = new FileReader()
    reader.onloadend = () => {
      setImagePreview(reader.result as string)
    }
    reader.readAsDataURL(file)
  }

  const handleImageUploadClick = async (): Promise<void> => {
    if (!selectedImage) {
      setImageError('imageRequired')
      return
    }

    const reader = new FileReader()
    reader.onloadend = () => {
      const base64Image = reader.result as string
      onImageUpload(
        {
          image: base64Image,
          fileName: selectedImage.name,
          contentType: selectedImage.type,
        },
        () => {
          // Success callback - clear the selected image and preview
          setSelectedImage(null)
          setImagePreview(null)
          if (fileInputRef.current) {
            fileInputRef.current.value = ''
          }
        }
      )
    }
    reader.readAsDataURL(selectedImage)
  }

  const handleCancelImage = (): void => {
    setSelectedImage(null)
    setImagePreview(null)
    setImageError('')
    if (fileInputRef.current) {
      fileInputRef.current.value = ''
    }
  }

  const handleFormSubmit = (values: ProfileFormValues): void => {
    onSubmit({ ...values, price: mentor.price || 'Free' })
  }

  return (
    <form className="space-y-8" onSubmit={handleSubmit(handleFormSubmit)}>
      <div>
        <label htmlFor="name" className="block mb-2 font-medium text-ink">{' '}{t('fullName')}{' '}</label>

        {errors.name && (
          <div className="text-sm text-danger mt-3 mb-2">{' '}{t('required')}{' '}</div>
        )}

        <input
          type="text"
          {...register('name', { required: true })}
          defaultValue={mentor.name}
          id="name"
          autoComplete="name"
          className={errors.name ? 'field field-error' : 'field'}
        />
      </div>

      <div>
        <label htmlFor="profilePicture" className="block mb-2 font-medium text-ink">{' '}{t('profilePhoto')}{' '}{' '}
          <a data-tooltip-id="photo-tip">
            <FontAwesomeIcon icon={faQuestionCircle} />
          </a>
          <Tooltip id="photo-tip" place="right">
            <span>{' '}{t('photoHintPrefix')}{' '}{MAX_IMAGE_FILE_LABEL}.
              <br />{' '}{t('photoExperimental')}{' '}</span>
          </Tooltip>
        </label>

        <div className="mt-2 space-y-4">
          {(tempImagePreview || !photoFailed) && !imagePreview && (
            <div className="flex items-center space-x-4">
              {tempImagePreview ? (
                // eslint-disable-next-line @next/next/no-img-element
                <img
                  src={tempImagePreview}
                  alt={t('currentProfile')}
                  className="w-24 h-24 rounded-field object-contain"
                />
              ) : (
                <Image
                  src={`/api/mentor/profile/photo?v=${updatedAtToVersion(mentor.updatedAt) ?? 0}`}
                  alt={t('currentProfile')}
                  className="w-24 h-24 rounded-field object-contain"
                  width={40}
                  height={40}
                  unoptimized
                  onError={() => setPhotoFailed(true)}
                  key={mentor.updatedAt ?? mentor.photo_url}
                />
              )}
              <span className="text-sm text-ink-soft">{' '}{t('currentPhoto')}{' '}</span>
            </div>
          )}

          {imagePreview && (
            <div className="flex items-center space-x-4">
              <Image
                src={imagePreview}
                alt={t('preview')}
                className="w-24 h-24 rounded-field object-contain"
                unoptimized
                width={40}
                height={40}
              />
              <span className="text-sm text-ink-soft">{' '}{t('preview')}{' '}</span>
            </div>
          )}

          <div className="flex items-center space-x-4">
            <input
              ref={fileInputRef}
              type="file"
              id="profilePicture"
              accept="image/jpeg,image/jpg,image/png,image/webp"
              onChange={handleImageChange}
              className="block w-full text-sm text-ink-soft file:mr-4 file:py-2 file:px-4 file:rounded-field file:border-0 file:text-sm file:font-medium file:bg-brand-cobalt/10 file:text-brand-cobalt hover:file:bg-brand-cobalt/20"
            />
          </div>

          {selectedImage && (
            <div className="flex items-center space-x-4">
              <button
                type="button"
                onClick={handleImageUploadClick}
                className="button"
                disabled={imageUploadStatus === 'loading'}
              >
                {imageUploadStatus === 'loading' ? (
                  <>
                    <FontAwesomeIcon className="animate-spin" icon={faCircleNotch} />
                    <span className="ml-2">{' '}{t('uploading')}{' '}</span>
                  </>
                ) : (
                  <span>{' '}{t('uploadPhoto')}{' '}</span>
                )}
              </button>

              <button
                type="button"
                onClick={handleCancelImage}
                className="text-sm text-ink-soft hover:text-ink"
                disabled={imageUploadStatus === 'loading'}
              >{' '}{t('cancel')}{' '}</button>
            </div>
          )}

          {imageUploadStatus === 'success' && (
            <div className="text-sm text-mint-ink">{' '}{t('photoUploaded')}{' '}</div>
          )}

          {imageUploadStatus === 'error' && (
            <div className="text-sm text-danger">{' '}{t('photoUploadError')}{' '}</div>
          )}

          {imageError && (
            <div className="text-sm text-danger" role="alert">
              {imageError}
            </div>
          )}
        </div>
      </div>

      <div>
        <label htmlFor="job" className="block mb-2 font-medium text-ink">{' '}{t('jobTitle')}{' '}</label>

        {errors.job && (
          <div className="text-sm text-danger mt-3 mb-2">{' '}{t('required')}{' '}</div>
        )}

        <input
          type="text"
          {...register('job', { required: true })}
          defaultValue={mentor.job}
          id="job" placeholder={t('jobPlaceholder')}
          autoComplete="organization-title"
          className={errors.job ? 'field field-error' : 'field'}
        />
      </div>

      <div>
        <label htmlFor="workplace" className="block mb-2 font-medium text-ink">{' '}{t('company')}{' '}{' '}
          <a data-tooltip-id="workplace-tip">
            <FontAwesomeIcon icon={faQuestionCircle} />
          </a>
          <Tooltip id="workplace-tip" place="right">
            <span>{' '}{t('companyHint')}{' '}</span>
          </Tooltip>
        </label>

        {errors.workplace && (
          <div className="text-sm text-danger mt-3 mb-2">{' '}{t('required')}{' '}</div>
        )}

        <input
          type="text"
          {...register('workplace', { required: true })}
          defaultValue={mentor.workplace}
          id="workplace" placeholder={t('companyPlaceholder')}
          autoComplete="organization"
          className={errors.workplace ? 'field field-error' : 'field'}
        />
      </div>

      <div className="flex space-x-8">
        <div>
          <label htmlFor="experience" className="block mb-2 font-medium text-ink">{' '}{t('experience')}{' '}</label>

          {errors.experience && (
            <div className="text-sm text-danger mt-3 mb-2">{' '}{t('required')}{' '}</div>
          )}

          <Controller
            name="experience"
            control={control}
            defaultValue={mentor.experience || ''}
            rules={{ required: true }}
            render={({ field }) => (
              <FormSelect id="experience" label={t('experience')} placeholder={t('chooseOne')}
                options={experienceOptions.map(([value, label]) => ({ value, label }))}
                value={field.value} onChange={field.onChange} onBlur={field.onBlur} triggerRef={field.ref}
                invalid={Boolean(errors.experience)} />
            )}
          />
        </div>

      </div>

      <div>
        <label htmlFor="react-select-mentor-profile-tags-input" className="block mb-2 font-medium text-ink">{' '}{t('specialization')}{' '}{' '}
          <a data-tooltip-id="tags-tip">
            <FontAwesomeIcon icon={faQuestionCircle} />
          </a>
          <Tooltip id="tags-tip" place="right">
            <span>{' '}{t('specializationHint')}{' '}<br />{' '}{t('tagsSearchHint')}{' '}<br />{' '}{t('tagsProfileHint')}{' '}<br />{' '}{t('tagsValidation')}{' '}</span>
          </Tooltip>
        </label>

        <Controller
          name="tags"
          control={control}
          defaultValue={mentor.tags}
          render={({ field }) => (
            <Select<TagOption, true>
              instanceId="mentor-profile-tags"
              inputId="react-select-mentor-profile-tags-input"
              onBlur={field.onBlur}
              ref={field.ref}
              isMulti
              value={tagsToOptions(field.value || [], locale)}
              onChange={(newValue: MultiValue<TagOption>) => {
                if (newValue.length < field.value.length || newValue.length <= MAX_TAGS) {
                  field.onChange(newValue.map((opt) => opt.value))
                }
              }}
              options={specializationOptionGroups(locale)}
              closeMenuOnSelect={false}
              placeholder={t('selectTags')}
              noOptionsMessage={() => t('noOptions')}
              styles={tagSelectStyles()}
              classNamePrefix="react-select"
            />
          )}
        />
      </div>

      <div>
        <label htmlFor="about" className="block mb-2 font-medium text-ink">{' '}{t('about')}{' '}{' '}
          <a data-tooltip-id="about-tip">
            <FontAwesomeIcon icon={faQuestionCircle} />
          </a>
          <Tooltip id="about-tip" place="right">
            <span>{' '}{t('aboutHint')}{' '}</span>
          </Tooltip>
        </label>

        {errors.about && (
          <div className="text-sm text-danger mt-3 mb-2">{' '}{t('required')}{' '}</div>
        )}

        <div className="mt-1">
          <Controller
            name="about"
            control={control}
            defaultValue={mentor.about || ''}
            rules={{ required: true }}
            render={({ field }) => (
              <Wysiwyg
                content={field.value}
                placeholder={t('aboutPlaceholder')}
                label={t('about')}
                onUpdate={(editor) => field.onChange(editor.getHTML())}
              />
            )}
          />
        </div>
      </div>

      <div>
        <label htmlFor="description" className="block mb-2 font-medium text-ink">{' '}{t('help')}{' '}{' '}
          <a data-tooltip-id="description-tip">
            <FontAwesomeIcon icon={faQuestionCircle} />
          </a>
          <Tooltip id="description-tip" place="right">
            <span>{' '}{t('helpHint')}{' '}<br />
            </span>
            <em>
              <span>{' '}{t('helpExampleIntro')}{' '}</span>
              <ul>
                <li>{' '}{t('helpExampleKubernetes')}{' '}</li>
                <li>{' '}{t('helpExampleProcesses')}{' '}</li>
                <li>{' '}{t('helpExampleStartup')}{' '}</li>
              </ul>
            </em>
            <br />
            <span>{' '}{t('menteeLevelsHint')}{' '}<em>{' '}{t('menteeLevelsExample')}{' '}</em>
            </span>
          </Tooltip>
        </label>

        {errors.description && (
          <div className="text-sm text-danger mt-3 mb-2">{' '}{t('required')}{' '}</div>
        )}

        <div className="mt-1">
          <Controller
            name="description"
            control={control}
            defaultValue={mentor.description || ''}
            rules={{ required: true }}
            render={({ field }) => (
              <Wysiwyg
                content={field.value}
                placeholder={t('helpPlaceholder')}
                label={t('help')}
                onUpdate={(editor) => field.onChange(editor.getHTML())}
              />
            )}
          />
        </div>
      </div>

      <div>
        <label htmlFor="competencies" className="block mb-2 font-medium text-ink">{' '}{t('skills')}{' '}{' '}
          <a data-tooltip-id="competencies-tip">
            <FontAwesomeIcon icon={faQuestionCircle} />
          </a>
          <Tooltip id="competencies-tip" place="right">
            <span>{' '}{t('skillsHint')}{' '}</span>
          </Tooltip>
        </label>

        {errors.competencies && (
          <div className="text-sm text-danger mt-3 mb-2">{' '}{t('required')}{' '}</div>
        )}

        <input
          type="text"
          {...register('competencies', { required: true })}
          defaultValue={mentor.competencies}
          id="competencies" placeholder="ОВОС, QGIS"
          className={errors.competencies ? 'field field-error' : 'field'}
        />
      </div>

      <div>
        <label htmlFor="calendarUrl" className="block mb-2 font-medium text-ink">{' '}{t('calendarLabel')}{' '}{' '}
          <a data-tooltip-id="calendar-tip">
            <FontAwesomeIcon icon={faQuestionCircle} />
          </a>
          <Tooltip id="calendar-tip" place="right">
            <span>{' '}{t('calendarHint')}{' '}</span>
          </Tooltip>
        </label>

        {errors.calendarUrl && (
          <div className="text-sm text-danger mt-3 mb-2">{' '}{t('calendarValidation')}{' '}</div>
        )}

        <input
          type="text"
          {...register('calendarUrl', {
            // Trim first: a pasted booking link often carries surrounding
            // whitespace, which the API's https_url tag rejects.
            setValueAs: (value: string) => value.trim(),
            validate: {
              checkUrl: isValidCalendarUrl,
            },
          })}
          defaultValue={mentor.calendarUrl || ''}
          id="calendarUrl"
          className={errors.calendarUrl ? 'field field-error' : 'field'}
        />
      </div>

      {isError && (
        <div className="text-danger">{' '}{t('saveError')}{' '}</div>
      )}

      <button type="submit" className="button" disabled={isLoading}>
        {isLoading ? (
          <>
            <FontAwesomeIcon className="animate-spin" icon={faCircleNotch} />
            <span className="ml-2">{' '}{t('saving')}{' '}</span>
          </>
        ) : (
          <span>{' '}{t('save')}{' '}</span>
        )}
      </button>
    </form>
  )
}