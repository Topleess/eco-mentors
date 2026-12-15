import type { StylesConfig } from 'react-select'

export interface TagOption { value: string; label: string }

export const tagSelectStyles = (invalid = false): StylesConfig<TagOption, true> => ({
  control: (base, state) => ({
    ...base,
    padding: '5px 6px',
    borderWidth: '1.5px',
    borderColor: invalid ? 'var(--om-danger)' : state.isFocused ? 'var(--om-bar)' : 'var(--om-line)',
    borderRadius: '12px',
    boxShadow: state.isFocused ? '0 0 0 3px rgb(8 103 84 / 0.13)' : 'none',
    transition: 'border-color 120ms ease-out, box-shadow 120ms ease-out',
    '&:hover': {
      borderColor: invalid ? 'var(--om-danger)' : state.isFocused ? 'var(--om-bar)' : 'var(--om-line)',
    },
  }),
  multiValue: (base) => ({
    ...base,
    borderRadius: '999px',
    backgroundColor: 'var(--ec-light-green)', // brand navy
    transition: 'background-color 120ms ease-in-out',
  }),
  multiValueLabel: (base) => ({
    ...base,
    color: 'var(--om-ink)',
    fontSize: '0.8125rem',
    fontWeight: 600,
    lineHeight: '1.25rem',
    padding: '0.1875rem 0.25rem 0.1875rem 0.625rem',
  }),
  multiValueRemove: (base) => ({
    ...base,
    color: 'var(--om-ink)',
    borderRadius: '0 999px 999px 0',
    paddingRight: '0.5rem',
    '&:hover': {
      backgroundColor: 'var(--ec-green)', // navy, one step darker
      color: 'var(--om-ink)',
    },
  }),
  option: (base, state) => ({
    ...base,
    fontSize: '0.875rem',
    lineHeight: '1.25rem',
    padding: '0.5rem 0.75rem',
    color: 'var(--om-ink)', // ink
    backgroundColor: state.isSelected ? 'var(--ec-light-green)' : state.isFocused ? 'var(--om-paper-dim)' : 'white',
    '&:active': {
      backgroundColor: 'var(--ec-light-green)', // surface-deep
    },
  }),
  menu: (base) => ({
    ...base,
    border: '1px solid var(--om-line)', // --om-line
    borderRadius: '12px',
    overflow: 'hidden',
    boxShadow: '0 16px 36px -12px rgb(0 0 0 / 0.25)', // shadow-dropdown
  }),
  input: (base) => ({
    ...base,
    fontSize: '0.875rem',
    lineHeight: '1.25rem',
    'input:focus': { boxShadow: 'none', outline: 'none' },
  }),
  placeholder: (base) => ({
    ...base,
    fontSize: '0.875rem',
    color: 'var(--om-ink-soft)', // ink-soft
  }),
})
