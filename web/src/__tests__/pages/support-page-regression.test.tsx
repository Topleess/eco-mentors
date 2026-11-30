import { render, screen } from '@testing-library/react'
import { readFileSync } from 'fs'
import { join } from 'path'
import { I18nProvider } from '@/i18n'
import Donate from '@/pages/donate'
import About from '@/pages/about'

jest.mock('next/head', () => ({ __esModule: true, default: () => null }))
jest.mock('@/components', () => ({ Footer: () => null, NavHeader: () => null, MetaHeader: () => null, Section: ({ children }: { children: React.ReactNode }) => <section>{children}</section> }))

test('donation section identifies CloudTips and links to the external provider', () => {
  render(<I18nProvider locale="ru"><Donate /></I18nProvider>)
  expect(screen.getByRole('heading', { name: 'Как поддержать' })).toBeInTheDocument()
  expect(screen.getByRole('img', { name: 'CloudTips' })).toBeInTheDocument()
  expect(screen.getByRole('link', { name: /Поддержать на CloudTips/ })).toHaveAttribute('href', 'https://pay.cloudtips.ru/p/68b88af6')
})

test('about support link follows video and shares its text-link styling', () => {
  render(<I18nProvider locale="ru"><About /></I18nProvider>)
  const video = screen.getByRole('link', { name: /видео/i })
  const support = screen.getByRole('link', { name: 'Поддержать проект' })
  expect(video.parentElement?.nextElementSibling).toBe(support.parentElement)
  expect(support).toHaveAttribute('href', '/donate')
  expect(support.className).toBe(video.className)
})

test('social card contains the approved two lines', () => {
  const svg = readFileSync(join(process.cwd(), 'public/images/banner.svg'), 'utf8')
  expect(svg).toContain('Сообщество наставников в сфере экологии')
  expect(svg).toContain('и устойчивом развитии')
})
