import { fireEvent, render, screen, within } from '@testing-library/react'
import { I18nProvider } from '@/i18n'
import { VacancyEditor } from './VacancyEditor'

jest.mock('./TelegramPublish', () => ({ TelegramPublish: () => null }))

test('public preview follows the unsaved source link and excludes unsafe links and private fields', () => {
  render(<I18nProvider locale="ru"><VacancyEditor dictionaries={{ industries: [], cities: [] }} onSave={jest.fn()} onCancel={() => {}} /></I18nProvider>)
  const preview = screen.getByRole('region', { name: 'Предпросмотр вакансии' })
  const input = screen.getByLabelText('Публичная ссылка на вакансию (необязательно)')
  fireEvent.change(input, { target: { value: 'https://example.org/first' } })
  expect(within(preview).getByRole('link')).toHaveAttribute('href', 'https://example.org/first')
  expect(preview).toHaveTextContent('https://example.org/first')
  fireEvent.change(input, { target: { value: 'http://example.org/second' } })
  expect(within(preview).getByRole('link')).toHaveAttribute('href', 'http://example.org/second')
  fireEvent.change(input, { target: { value: 'https://EXAMPLE.org/path?q=hello%20world#section' } })
  expect(preview).toHaveTextContent('https://EXAMPLE.org/path?q=hello%20world#section')
  expect(within(preview).getByRole('link')).toHaveAttribute('href', 'https://EXAMPLE.org/path?q=hello%20world#section')
  for (const unsafe of ['javascript:alert(1)', 'https://user:pass@example.org/']) {
    fireEvent.change(input, { target: { value: unsafe } })
    expect(within(preview).queryByRole('link')).not.toBeInTheDocument()
  }
  expect(preview).not.toHaveTextContent(/Контакт работодателя|Telegram/)
})
