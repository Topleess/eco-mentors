import { fireEvent, render, screen, within } from '@testing-library/react'
import NavHeader from '@/components/layout/NavHeader'
import Footer from '@/components/layout/Footer'
import { I18nProvider } from '@/i18n'

jest.mock('@/components/layout/LanguageSwitcher', () => ({ __esModule: true, default: () => <span>LANGUAGE</span> }))

it.each([['ru', 'Будь в теме', 'Открыть меню'], ['en', 'Stay informed', 'Open menu']] as const)('uses the same ordered links on desktop and mobile in %s', (locale, label, menu) => {
  render(<I18nProvider locale={locale}><NavHeader /></I18nProvider>)
  const expected = ['/about', '/donate', '/vacancies', '/research', '/mentor/login', '/bementor']
  const desktop = screen.getByRole('navigation', { hidden: true })
  expect(within(desktop).getAllByRole('link', { hidden: true }).map(link => link.getAttribute('href'))).toEqual(expected)
  expect(within(desktop).getByText(label)).toHaveAttribute('href', '/research')
  fireEvent.click(screen.getByRole('button', { name: menu }))
  const mobile = screen.getAllByRole('navigation', { hidden: true })[1]
  expect(within(mobile).getAllByRole('link', { hidden: true }).map(link => link.getAttribute('href'))).toEqual(expected)
  expect(within(mobile).getByText(label)).toHaveAttribute('href', '/research')
  expect(within(mobile).getByText('LANGUAGE')).toBeInTheDocument()
})

it('retains the contextual back link', () => {
  render(<NavHeader backLink={{ href: '/mentors', label: 'Back' }} />)
  expect(screen.getByRole('link', { name: '← Back', hidden: true })).toHaveAttribute('href', '/mentors')
})

it('offers vacancy submission in the footer without removing FAQ and Telegram', () => {
  render(<I18nProvider locale="ru"><Footer /></I18nProvider>)
  expect(screen.getByRole('link', { name: 'Разместить вакансию' })).toHaveAttribute('href', '/vacancies/apply')
  expect(screen.getByRole('link', { name: 'Отказ от ответственности' })).toHaveAttribute('href', '/disclaimer')
  expect(screen.getByRole('link', { name: 'Вопросы и ответы' })).toHaveAttribute('href', '/faq')
  expect(screen.getByRole('link', { name: 'Telegram' })).toHaveAttribute('href', 'https://t.me/EcoCartaMsk')
})

it('styles the vacancy link like the other footer navigation links', () => {
  render(<I18nProvider locale="ru"><Footer /></I18nProvider>)
  const nav = within(screen.getByRole('navigation'))
  const vacancy = nav.getByRole('link', { name: 'Разместить вакансию' })
  expect(vacancy.className).toBe(nav.getByRole('link', { name: 'Стать ментором' }).className)
  expect(vacancy).not.toHaveClass('button-secondary')
})
