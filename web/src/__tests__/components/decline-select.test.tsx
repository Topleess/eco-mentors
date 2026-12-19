import { render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { I18nProvider } from '@/i18n'
import DeclineModal from '@/components/mentor-admin/DeclineModal'

test('Escape closes the reason menu before closing the dialog', async () => {
  const user = userEvent.setup()
  const close = jest.fn()
  render(<I18nProvider locale="ru"><DeclineModal isOpen onClose={close} onConfirm={jest.fn()} menteName="Ada" /></I18nProvider>)
  await user.click(screen.getByRole('button', { name: 'Причина отказа' }))
  expect(screen.getByRole('listbox')).toBeInTheDocument()
  await user.keyboard('{Escape}')
  await waitFor(() => expect(screen.queryByRole('listbox')).not.toBeInTheDocument())
  expect(close).not.toHaveBeenCalled()
  await user.keyboard('{Escape}')
  expect(close).toHaveBeenCalledTimes(1)
})
