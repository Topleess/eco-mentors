import { fireEvent, render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import Page from '@/pages/admin/mentors/[id]'
import * as api from '@/lib/admin-moderation-api'
import type { AdminMentorDetails } from '@/types'

const mockRouter = { query: { id: 'fixture' }, replace: jest.fn() }
const mockSession = { role: 'admin' }
jest.mock('next/router', () => ({ useRouter: () => mockRouter }))
jest.mock('@/lib/admin-moderation-api')
jest.mock('@/components/admin-moderation/utils', () => ({ moderationStatusLabel: (status: string) => status }))
jest.mock('@/components/admin-moderation', () => ({
  AdminAuthProvider: ({ children }: { children: React.ReactNode }) => children,
  AdminLayout: ({ children }: { children: React.ReactNode }) => <main>{children}</main>,
  useAdminAuth: () => ({ isAuthenticated: true, isLoading: false, session: mockSession }),
  moderationStatusBadgeClass: () => '',
}))
jest.mock('@/components', () => ({ AuthGateScreen: () => null, NoIndexHead: () => null, DeleteProfileDialog: () => null }))
jest.mock('@/components/forms/Wysiwyg', () => ({ __esModule: true, default: () => null }))
jest.mock('@/lib/username', () => ({ useUsernameAvailability: () => ({ status: 'idle' }), isUsernameFormatValid: () => true, USERNAME_MAX_LENGTH: 40 }))
const mentor = { id: 1, sortOrder: 0, createdAt: '2026-01-01', mentorId: 'fixture', slug: 'fixture', name: 'Synthetic mentor', email: 'fixture@example.test', contact: '', job: '', workplace: '', experience: '', price: 'Free', tags: [], about: '', description: '', competencies: '', calendarUrl: '', status: 'pending', requestsCount: 0, updatedAt: '2026-01-01' } as AdminMentorDetails
beforeEach(() => jest.clearAllMocks())

test('admin preserves legacy experience and can select a canonical value', async () => {
  const user = userEvent.setup()
  const legacy = { ...mentor, experience: '20+ years' }
  jest.mocked(api.getModerationMentorById).mockResolvedValue(legacy)
  jest.mocked(api.updateModerationMentor).mockResolvedValue(legacy)
  render(<Page />)
  const select = await screen.findByRole('button', { name: /experience/i })
  expect(select).toHaveTextContent('20+ years')
  await user.click(screen.getByRole('button', { name: /^save/i }))
  await waitFor(() => expect(api.updateModerationMentor).toHaveBeenCalledWith('fixture', expect.objectContaining({ experience: '20+ years' })))
  await user.click(select)
  await user.click(screen.getByRole('option', { name: '5-10 years' }))
  await user.click(screen.getByRole('button', { name: /^save/i }))
  await waitFor(() => expect(api.updateModerationMentor).toHaveBeenLastCalledWith('fixture', expect.objectContaining({ experience: '5-10' })))
})

test.each(['active', 'inactive', 'declined'])('hides moderation actions for %s profiles', async (status) => {
  jest.mocked(api.getModerationMentorById).mockResolvedValue({ ...mentor, status } as AdminMentorDetails)
  render(<Page />)
  await screen.findByDisplayValue('Synthetic mentor')
  expect(screen.queryByRole('button', { name: 'Approve' })).not.toBeInTheDocument()
  expect(screen.queryByRole('button', { name: 'Decline…' })).not.toBeInTheDocument()
  expect(screen.queryByRole('button', { name: 'Return for edits…' })).not.toBeInTheDocument()
})

test('pending offers all actions and hides them after approval', async () => {
  jest.mocked(api.getModerationMentorById).mockResolvedValue(mentor)
  jest.mocked(api.approveModerationMentor).mockResolvedValue({ ...mentor, status: 'active' })
  render(<Page />)
  const approve = await screen.findByRole('button', { name: 'Approve' })
  expect(screen.getByRole('button', { name: 'Decline…' })).toBeInTheDocument()
  expect(screen.getByRole('button', { name: 'Return for edits…' })).toBeInTheDocument()
  fireEvent.click(approve)
  await waitFor(() => {
    expect(api.approveModerationMentor).toHaveBeenCalledWith('fixture')
    expect(screen.queryByRole('button', { name: 'Approve' })).not.toBeInTheDocument()
    expect(screen.queryByRole('button', { name: 'Decline…' })).not.toBeInTheDocument()
  })
})

test('pending previously activated mentor cannot be returned', async () => {
  jest.mocked(api.getModerationMentorById).mockResolvedValue({ ...mentor, activatedAt: '2026-01-01' })
  render(<Page />)
  expect(await screen.findByRole('button', { name: 'Approve' })).toBeInTheDocument()
  expect(screen.getByRole('button', { name: 'Decline…' })).toBeInTheDocument()
  expect(screen.queryByRole('button', { name: 'Return for edits…' })).not.toBeInTheDocument()
})

test('returned draft preserves admin approve and decline but not return', async () => {
  jest.mocked(api.getModerationMentorById).mockResolvedValue({ ...mentor, status: 'draft', moderationNote: 'Please edit' })
  render(<Page />)
  expect(await screen.findByRole('button', { name: 'Approve' })).toBeInTheDocument()
  expect(screen.getByRole('button', { name: 'Decline…' })).toBeInTheDocument()
  expect(screen.queryByRole('button', { name: 'Return for edits…' })).not.toBeInTheDocument()
})

test('hides actions after decline confirmation', async () => {
  jest.mocked(api.getModerationMentorById).mockResolvedValue(mentor)
  jest.mocked(api.declineModerationMentor).mockResolvedValue({ ...mentor, status: 'declined' })
  render(<Page />)
  fireEvent.click(await screen.findByRole('button', { name: 'Decline…' }))
  fireEvent.click(screen.getByRole('button', { name: 'Confirm decline' }))
  await waitFor(() => {
    expect(api.declineModerationMentor).toHaveBeenCalledWith('fixture')
    expect(screen.queryByRole('button', { name: 'Approve' })).not.toBeInTheDocument()
    expect(screen.queryByRole('button', { name: 'Decline…' })).not.toBeInTheDocument()
  })
})

test('returning a pending profile shows the returned draft actions', async () => {
  jest.mocked(api.getModerationMentorById).mockResolvedValue(mentor)
  jest.mocked(api.returnModerationMentor).mockResolvedValue({ ...mentor, status: 'draft', moderationNote: 'Please edit' })
  render(<Page />)
  fireEvent.click(await screen.findByRole('button', { name: 'Return for edits…' }))
  fireEvent.change(screen.getByRole('textbox', { name: /what should the mentor fix/i }), { target: { value: 'Please edit' } })
  fireEvent.click(screen.getByRole('button', { name: 'Return to mentor' }))
  await waitFor(() => {
    expect(api.returnModerationMentor).toHaveBeenCalledWith('fixture', 'Please edit')
    expect(screen.getByText('Please edit')).toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'Approve' })).toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'Decline…' })).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: 'Return for edits…' })).not.toBeInTheDocument()
  })
})

test('deleted pending profile has no moderation actions', async () => {
  jest.mocked(api.getModerationMentorById).mockResolvedValue({ ...mentor, deletedAt: '2026-01-01' })
  render(<Page />)
  await screen.findByDisplayValue('Synthetic mentor')
  expect(screen.queryByRole('button', { name: 'Approve' })).not.toBeInTheDocument()
  expect(screen.queryByRole('button', { name: 'Decline…' })).not.toBeInTheDocument()
  expect(screen.queryByRole('button', { name: 'Return for edits…' })).not.toBeInTheDocument()
})
