import { render, screen } from '@testing-library/react'
import MentorAdminLayout from '@/components/mentor-admin/MentorAdminLayout'

jest.mock('next/router', () => ({ useRouter: () => ({ pathname: '/mentor/profile/edit', push: jest.fn() }) }))
jest.mock('@/components/mentor-admin/MentorAuthContext', () => ({ useMentorAuth: () => ({ session: { name: 'Test Mentor' }, logout: jest.fn() }) }))

it('keeps the desktop sidebar viewport-bound and independently scrollable', () => {
  const { container } = render(<MentorAdminLayout>Profile</MentorAdminLayout>)
  const sidebar = container.querySelector('aside')!
  expect(sidebar).toHaveClass('md:sticky', 'md:top-0', 'md:h-screen', 'md:overflow-y-auto', 'md:self-start')
  expect(screen.getByText('Test Mentor')).toBeInTheDocument()
  expect(sidebar.querySelector('button')).toBeInTheDocument()
})
