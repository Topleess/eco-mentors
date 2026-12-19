import { render, screen } from '@testing-library/react'
import { I18nProvider } from '@/i18n'
import LanguageSwitcher from '@/components/layout/LanguageSwitcher'

jest.mock('next/compat/router', () => ({ useRouter: () => ({}) }))

test('language selector exposes a compact shared button', () => {
  render(<I18nProvider locale="ru"><LanguageSwitcher /></I18nProvider>)
  expect(screen.getByRole('button', { name: 'Язык' })).toHaveTextContent('RU')
  expect(screen.getByRole('button', { name: 'Язык' })).toHaveClass('field-select-compact')
})
