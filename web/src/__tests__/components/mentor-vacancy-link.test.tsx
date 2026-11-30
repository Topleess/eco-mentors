import { fireEvent, render, screen, within } from '@testing-library/react'
import MentorAdminLayout from '@/components/mentor-admin/MentorAdminLayout'
import { I18nProvider } from '@/i18n'

jest.mock('next/router', () => ({ useRouter: () => ({ pathname: '/mentor', push: jest.fn() }) }))
jest.mock('@/components/mentor-admin/MentorAuthContext', () => ({ useMentorAuth: () => ({ session: { name: 'Mentor' }, logout: jest.fn() }) }))
jest.mock('@/components/layout/LanguageSwitcher', () => () => null)

it('offers the existing vacancy workflow in both mentor menus', () => {
  render(<I18nProvider locale="ru"><MentorAdminLayout>Content</MentorAdminLayout></I18nProvider>)
  expect(screen.getByRole('link', { name: 'Предложить вакансию' })).toHaveAttribute('href', '/vacancies/apply')
  fireEvent.click(screen.getByRole('button', { name: 'Меню' }))
  const menus = screen.getAllByRole('navigation')
  expect(within(menus[1]).getByRole('link', { name: 'Предложить вакансию' })).toHaveAttribute('href', '/vacancies/apply')
})
