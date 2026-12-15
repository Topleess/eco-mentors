import { Listbox, ListboxButton, ListboxOption, ListboxOptions } from '@headlessui/react'
import classNames from 'classnames'
import { useEffect, useId, useRef, useState, type Ref } from 'react'
import { useTranslation } from '@/i18n'
import { messages } from '@/i18n/messages/forms'

export interface FormSelectOption {
  value: string
  label: string
  disabled?: boolean
}

interface FormSelectProps {
  label: string
  options: readonly FormSelectOption[]
  value?: string
  defaultValue?: string
  onChange?: (value: string) => void
  onBlur?: () => void
  triggerRef?: Ref<HTMLButtonElement>
  id?: string
  name?: string
  required?: boolean
  disabled?: boolean
  placeholder?: string
  className?: string
  compact?: boolean
  invalid?: boolean
  describedBy?: string
  inline?: boolean
}

export function FormSelect({
  label, options, value, defaultValue = '', onChange, onBlur, triggerRef,
  id, name, required, disabled, placeholder, className, compact, invalid,
  describedBy, inline,
}: FormSelectProps): JSX.Element {
  const { t } = useTranslation(messages)
  const [uncontrolled, setUncontrolled] = useState(defaultValue)
  const [missing, setMissing] = useState(false)
  const button = useRef<HTMLButtonElement | null>(null)
  const errorId = useId()
  const valueId = useId()
  const current = value ?? uncontrolled
  const selected = options.find(option => option.value === current)
  const showError = Boolean(required && missing && !current && !disabled)

  useEffect(() => {
    const form = button.current?.form
    if (!form) return
    const reset = (): void => {
      setUncontrolled(defaultValue)
      setMissing(false)
    }
    form.addEventListener('reset', reset)
    return () => form.removeEventListener('reset', reset)
  }, [defaultValue])

  return (
    <div className={classNames('relative min-w-0', compact && 'inline-block max-w-full')}>
      <Listbox value={current} disabled={disabled} onChange={(next: string) => {
        if (value === undefined) setUncontrolled(next)
        setMissing(false)
        onChange?.(next)
      }}>
        <ListboxButton
          ref={node => {
            button.current = node
            if (typeof triggerRef === 'function') triggerRef(node)
            else if (triggerRef) triggerRef.current = node
          }}
          id={id}
          type="button"
          aria-label={label}
          aria-invalid={invalid || showError || undefined}
          aria-describedby={[valueId, describedBy, showError && errorId].filter(Boolean).join(' ')}
          onBlur={onBlur}
          onKeyDownCapture={event => {
            if (event.key !== 'Enter' || event.nativeEvent.isComposing) return
            // Headless UI's trigger sends Enter to the parent form by default.
            event.preventDefault()
            event.stopPropagation()
            if (!event.repeat) {
              event.currentTarget.dispatchEvent(new KeyboardEvent('keydown', { key: 'ArrowDown', bubbles: true, cancelable: true }))
            }
          }}
          className={classNames('field field-select', compact && 'field-select-compact', (invalid || showError) && 'field-error', className)}
        >
          <span id={valueId} className={classNames('min-w-0 break-words', (!selected || (current === '' && placeholder !== undefined)) && 'text-ink-soft')}>
            {(current === '' && placeholder !== undefined) ? placeholder : (selected?.label ?? placeholder ?? t('chooseOne'))}
          </span>
          <svg width="12" height="8" viewBox="0 0 12 8" fill="none" aria-hidden="true" className="field-select-chevron">
            <path d="m1 1.5 5 5 5-5" stroke="currentColor" strokeWidth="1.5" strokeLinecap="round" strokeLinejoin="round" />
          </svg>
        </ListboxButton>
        <ListboxOptions
          anchor={inline ? undefined : { to: 'bottom start', gap: 6, padding: 8 }}
          modal={false}
          className={classNames('field-menu z-[70] max-h-80 overscroll-contain', inline ? 'absolute inset-x-0 top-full mt-1.5' : 'w-[var(--button-width)] [--anchor-max-height:min(20rem,55dvh)]', compact && 'min-w-[7rem]')}
        >
          {options.map(option => (
            <ListboxOption key={option.value} value={option.value} disabled={option.disabled} className="field-menu-option group">
              <span className="min-w-0 break-words">{option.label}</span>
              <svg width="16" height="16" viewBox="0 0 16 16" fill="none" aria-hidden="true" className="invisible flex-none group-data-[selected]:visible">
                <path d="m3 8 3 3 7-7" stroke="currentColor" strokeWidth="1.5" strokeLinecap="round" strokeLinejoin="round" />
              </svg>
            </ListboxOption>
          ))}
        </ListboxOptions>
      </Listbox>
      {required ? (
        // Unlike type=hidden, this proxy participates in the enclosing form's required-field check.
        <input type="text" name={name} value={current} disabled={disabled} required onChange={() => {}}
          tabIndex={-1} aria-hidden="true" className="sr-only" onInvalid={event => {
            event.preventDefault()
            const firstInvalid = Array.from(event.currentTarget.form?.elements ?? []).find(element =>
              (element instanceof HTMLInputElement || element instanceof HTMLSelectElement || element instanceof HTMLTextAreaElement) &&
              element.willValidate && !element.validity.valid,
            )
            setMissing(true)
            // Native validation can still focus a later required input after this event.
            if (!firstInvalid || firstInvalid === event.currentTarget) {
              requestAnimationFrame(() => button.current?.focus())
            }
          }} />
      ) : name && <input type="hidden" name={name} value={current} disabled={disabled} />}
      {showError && <p id={errorId} role="alert" className="m-0 mt-1.5 text-sm text-danger">{t('required')}</p>}
    </div>
  )
}
