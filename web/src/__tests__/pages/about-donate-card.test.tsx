import { render, screen, within } from '@testing-library/react'
import { I18nProvider } from '@/i18n'
import Donate from '@/pages/donate'
import About from '@/pages/about'

jest.mock('next/head', () => ({ __esModule: true, default: () => null }))
jest.mock('@/components', () => ({ Footer: () => null, NavHeader: () => null, MetaHeader: () => null, Section: ({ children }: { children: React.ReactNode }) => <section>{children}</section> }))

test('CloudTips card wraps its logo and links to the supplied payment page', () => {
  render(<I18nProvider locale="ru"><Donate /></I18nProvider>)
  const card = screen.getByRole('link', { name: /Поддержать на CloudTips/ })
  expect(card).toHaveAttribute('href', 'https://pay.cloudtips.ru/p/68b88af6')
  expect(within(card).getByRole('img', { name: 'CloudTips' })).toBeInTheDocument()
  expect(screen.queryByText('Пожертвование можно отправить на сайте CloudTips.')).not.toBeInTheDocument()
})

test('About contains the approved copy, existing resource links and adjacent support link', () => {
  render(<I18nProvider locale="ru"><About /></I18nProvider>)
  expect(screen.getByText(/Платформа EcoMentors — пространство для карьерного развития/)).toHaveTextContent('она помогает специалистам любого возраста сориентироваться в профессиях, увидеть реальные возможности и выстроить свой профессиональный путь.')
  expect(screen.getByText(/Платформа органично входит/)).toHaveTextContent('делает развитие в отрасли понятным и доступным.')
  expect(screen.getByText(/Все эти инструменты дополняют друг друга/)).toBeInTheDocument()
  expect(screen.getByText(/Вы можете свободно пользоваться всеми ресурсами проекта/)).toBeInTheDocument()
  expect(screen.getByRole('link', { name: 'Гайд по экологическим профессиям' })).toHaveAttribute('href', 'https://ecocareerguide.ru/')
  expect(screen.getByRole('link', { name: /Telegram.канал/ })).toHaveAttribute('href', 'https://t.me/EcoCartaMsk')
  const video = screen.getByRole('link', { name: 'Видеозаписи встреч с экспертами' })
  expect(video).toHaveAttribute('href', 'https://rutube.ru/video/e1b2aea3244dca0f496f12531c4cab7c/')
  expect(video.parentElement?.nextElementSibling).toContainElement(screen.getByRole('link', { name: 'Поддержать проект' }))
})

test('approved opening and closing copy retain their original paragraph boundaries', () => {
  render(<I18nProvider locale="ru"><About /></I18nProvider>)
  expect(screen.getByText(/Платформа EcoMentors — пространство/)).toHaveTextContent('профессиональный путь. Платформа органично входит в проект')
  expect(screen.getByText(/Все эти инструменты дополняют друг друга/)).toHaveTextContent('своём развитии. Вы можете свободно пользоваться всеми ресурсами проекта')
})
