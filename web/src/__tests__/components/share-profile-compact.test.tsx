import { render, screen, fireEvent, waitFor } from '@testing-library/react'
import ShareProfileCard from '@/components/mentor-admin/ShareProfileCard'

jest.mock('@/lib/analytics', () => ({ __esModule: true, default: { event: jest.fn(), events: { PROFILE_SHARE_CLICKED: 'share' } } }))

it('offers a compact copy link control without a social share panel', async () => {
  const writeText = jest.fn().mockResolvedValue(undefined)
  Object.defineProperty(navigator, 'clipboard', { configurable: true, value: { writeText } })
  render(<ShareProfileCard slug="example" />)
  expect(screen.queryByRole('button', { name: /linkedin/i })).not.toBeInTheDocument()
  expect(screen.queryByText(/share your profile/i)).not.toBeInTheDocument()
  fireEvent.click(screen.getByRole('button', { name: /copy link/i }))
  await waitFor(() => expect(writeText).toHaveBeenCalledWith(expect.stringContaining('/mentor/example')))
  expect(await screen.findByRole('button', { name: /copied/i })).toBeInTheDocument()
})
