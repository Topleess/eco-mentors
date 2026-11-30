import { render, screen, fireEvent, waitFor } from '@testing-library/react'
import StaffPage from '@/pages/admin/staff'

let mockLocale = 'en'
jest.mock('next/router', () => ({ useRouter: () => ({ replace: jest.fn(), pathname: '/admin/staff' }) }))
jest.mock('@/components/admin-moderation/AdminAuthContext', () => ({
  AdminAuthProvider: ({ children }: { children: React.ReactNode }) => <>{children}</>,
  useAdminAuth: () => ({ isAuthenticated: true, isLoading: false, session: { role: 'admin', name: 'Admin', moderatorId: 'self' }, logout: jest.fn(), refreshSession: jest.fn() }),
}))
jest.mock('@/i18n', () => ({ useLocale: () => mockLocale, useTranslation: () => ({ t: (s: string) => s }) }))
afterEach(() => { mockLocale = 'en'; jest.restoreAllMocks() })

test('uses shared accessible admin form fields', async () => {
  global.fetch = jest.fn().mockResolvedValue({ ok: true, json: async () => ({ accounts: [] }) })
  render(<StaffPage />)
  for (const label of ['Name', 'Email', 'Role']) {
    expect(await screen.findByLabelText(label)).toHaveClass('field', 'w-full', 'min-h-11')
  }
  expect(screen.getByRole('button', { name: 'Add account' })).toHaveClass('button')
})

test('creates a moderator and reloads the account list', async () => {
  const fetchMock = jest.fn().mockResolvedValue({ ok: true, json: async () => ({ accounts: [] }) })
  global.fetch = fetchMock
  render(<StaffPage />)
  fireEvent.change(await screen.findByLabelText('Name'), { target: { value: 'Test User' } })
  fireEvent.change(screen.getByLabelText('Email'), { target: { value: 'test@example.invalid' } })
  fireEvent.click(screen.getByRole('button', { name: 'Add account' }))
  await waitFor(() => expect(fetchMock).toHaveBeenCalledWith('/api/admin/staff', expect.objectContaining({ method: 'POST', body: JSON.stringify({ name: 'Test User', email: 'test@example.invalid', role: 'moderator' }) })))
})

test('updates a staff role', async () => {
  jest.spyOn(window, 'confirm').mockReturnValue(true)
  const fetchMock = jest.fn().mockResolvedValue({ ok: true, json: async () => ({ accounts: [{ id: '123', name: 'Jane', email: 'jane@example.invalid', role: 'moderator', active: true }] }) })
  global.fetch = fetchMock
  render(<StaffPage />)
  fireEvent.change(await screen.findByLabelText('Role for Jane'), { target: { value: 'admin' } })
  fireEvent.click(screen.getByRole('button', { name: 'Save Jane' }))
  await waitFor(() => expect(fetchMock).toHaveBeenCalledWith('/api/admin/staff/123', expect.objectContaining({ method: 'PUT', body: JSON.stringify({ role: 'admin', active: true }) })))
})

test('reserves native select arrow space and uses a disabled-safe secondary access action', async () => {
  global.fetch = jest.fn().mockResolvedValue({ ok: true, json: async () => ({ accounts: [{ id: '1', name: 'Jane', email: 'jane@example.invalid', role: 'moderator', active: true }] }) })
  render(<StaffPage />)
  expect(await screen.findByLabelText('Role for Jane')).toHaveClass('pr-10', 'min-h-11')
  expect(screen.getByLabelText('Role')).toHaveClass('pr-10')
  expect(screen.getByRole('button', { name: 'Revoke Jane' })).toHaveClass('button-secondary')
})

const jane = { id: '123', name: 'Jane', email: 'jane@example.invalid', role: 'moderator', active: true }
const accounts = (items: unknown[]) => ({ ok: true, json: async () => ({ accounts: items }) })

test('edits only the name and keeps the sign-in email read-only', async () => {
  const fetchMock = jest.fn()
    .mockResolvedValueOnce(accounts([jane]))
    .mockResolvedValueOnce({ ok: true, json: async () => ({ ok: true }) })
    .mockResolvedValueOnce(accounts([{ ...jane, name: 'New Name' }]))
  global.fetch = fetchMock
  render(<StaffPage />)
  fireEvent.click(await screen.findByRole('button', { name: 'Edit Jane' }))
  fireEvent.change(screen.getByLabelText('Name for Jane'), { target: { value: 'New Name' } })
  const email = screen.getByLabelText('Email for Jane')
  expect(email).toHaveValue(jane.email)
  expect(email).toHaveAttribute('readonly')
  expect(screen.getByText('You can’t change the sign-in email here.')).toBeInTheDocument()
  fireEvent.click(screen.getByRole('button', { name: 'Save changes' }))
  expect(await screen.findByText(/New Name — jane@example.invalid/)).toBeInTheDocument()
  expect(fetchMock).toHaveBeenCalledWith('/api/admin/staff/123', expect.objectContaining({ method: 'PUT', body: JSON.stringify({ name: 'New Name' }) }))
})

test.each([
  { locale: 'en', role: 'Role for Admin', revoke: 'Revoke Admin', handoff: /ask another administrator to sign in/i, edit: 'Edit Admin', email: 'Email for Admin' },
  { locale: 'ru', role: 'Роль: Admin', revoke: 'Отозвать: Admin', handoff: /попросите другого администратора войти/i, edit: 'Редактировать: Admin', email: 'Эл. почта: Admin' },
])('explains sign-in and access restrictions in $locale', async ({ locale, role, revoke, handoff, edit, email }) => {
  mockLocale = locale
  const self = { id: 'self', name: 'Admin', email: 'admin@example.invalid', role: 'admin', active: true }
  const fetchMock = jest.fn().mockResolvedValue(accounts([self]))
  global.fetch = fetchMock
  render(<StaffPage />)
  fireEvent.click(await screen.findByRole('button', { name: edit }))
  expect(screen.queryByLabelText(role)).not.toBeInTheDocument()
  expect(screen.queryByRole('button', { name: revoke })).not.toBeInTheDocument()
  expect(screen.getByText(handoff)).toBeInTheDocument()
  expect(screen.getByLabelText(email)).toHaveAttribute('readonly')
  expect(fetchMock).toHaveBeenCalledTimes(1)
})

test('requires explicit permanent deletion confirmation and does not offer self-deletion', async () => {
  const confirm = jest.spyOn(window, 'confirm').mockReturnValueOnce(false).mockReturnValueOnce(true).mockReturnValueOnce(true)
  const self = { ...jane, id: 'self', name: 'Admin', role: 'admin' }
  const fetchMock = jest.fn()
    .mockResolvedValueOnce(accounts([jane, self]))
    .mockResolvedValueOnce({ ok: false, status: 409, json: async () => ({ code: 'account_in_use' }) })
    .mockResolvedValueOnce({ ok: true })
    .mockResolvedValueOnce(accounts([self]))
  global.fetch = fetchMock
  render(<StaffPage />)
  const button = await screen.findByRole('button', { name: 'Delete Jane' })
  expect(screen.queryByRole('button', { name: 'Delete Admin' })).not.toBeInTheDocument()
  fireEvent.click(button)
  expect(confirm).toHaveBeenCalledWith(expect.stringContaining('permanently'))
  expect(confirm).toHaveBeenCalledWith(expect.stringContaining('jane@example.invalid'))
  expect(confirm).toHaveBeenCalledWith(expect.stringContaining('Audit history is kept'))
  expect(fetchMock).toHaveBeenCalledTimes(1)
  fireEvent.click(button)
  expect(await screen.findByRole('alert')).toHaveTextContent('Other records still reference this account')
  expect(button).toBeInTheDocument()
  fireEvent.click(button)
  await waitFor(() => expect(screen.queryByRole('button', { name: 'Delete Jane' })).not.toBeInTheDocument())
  expect(fetchMock).toHaveBeenCalledWith('/api/admin/staff/123', { method: 'DELETE' })
  confirm.mockRestore()
})
