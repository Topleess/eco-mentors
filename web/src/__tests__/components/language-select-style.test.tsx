import { render, screen } from '@testing-library/react'
import { I18nProvider } from '@/i18n'
import LanguageSwitcher from '@/components/layout/LanguageSwitcher'

jest.mock('next/compat/router', () => ({ useRouter: () => ({}) }))

test('language selector opts into the shared native select styling', () => {
  render(<I18nProvider locale="ru"><LanguageSwitcher /></I18nProvider>)
  expect(screen.getByRole('combobox', { name: 'Язык' })).toHaveClass('native-select', 'min-h-11')
})
