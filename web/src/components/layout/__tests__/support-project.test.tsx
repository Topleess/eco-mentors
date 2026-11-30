import { fireEvent, render, screen, within } from '@testing-library/react'
import NavHeader from '../NavHeader'
import Footer from '../Footer'
import Donate from '@/pages/donate'
import About from '@/pages/about'

jest.mock('@/i18n', () => ({ useTranslation: () => ({ t: (key: string) => key, locale: 'ru' }) }))
jest.mock('../LanguageSwitcher', () => function LanguageSwitcher() { return <button>RU / EN</button> })

test('support navigation is available in desktop and mobile header and footer', () => {
  render(<><NavHeader /><Footer /></>)
  expect(screen.getAllByRole('link', { name: 'Поддержать проект' })).toHaveLength(2)
  fireEvent.click(screen.getByRole('button', { name: 'openMenu' }))
  expect(screen.getAllByRole('link', { name: 'Поддержать проект' })).toHaveLength(3)
  screen.getAllByRole('link', { name: 'Поддержать проект' }).forEach(link => expect(link).toHaveAttribute('href', '/donate'))
})

test('donation page links to the supplied payment provider', () => {
  render(<Donate />)
  expect(screen.getByRole('heading', { name: 'Поддержать проект' })).toBeInTheDocument()
  expect(screen.getByRole('link', { name: 'Поддержать на CloudTips' })).toHaveAttribute('href', 'https://pay.cloudtips.ru/p/68b88af6')
})

test('about page offers support', () => {
  render(<About />)
  expect(within(screen.getByRole('main')).getByRole('link', { name: 'Поддержать проект' })).toHaveAttribute('href', '/donate')
  expect(screen.getByText('eco-mentors · О проекте')).toBeInTheDocument()
})

test('desktop and mobile navigation retain support when a back link is present', () => {
  const { container } = render(<NavHeader backLink={{ href: '/', label: 'Назад' }} />)
  const desktop = container.querySelector('nav')!
  expect(within(desktop).getByRole('link', { name: 'Поддержать проект' })).toHaveAttribute('href', '/donate')
  fireEvent.click(screen.getByRole('button', { name: 'openMenu' }))
  expect(within(document.getElementById('site-mobile-navigation')!).getByRole('link', { name: 'Поддержать проект' })).toHaveAttribute('href', '/donate')
})
