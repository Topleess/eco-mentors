import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { I18nProvider } from '@/i18n'
import { FeedbackForm } from '@/features/feedback/FeedbackForm'

jest.mock('@/components/forms/Captcha', () => ({ __esModule: true, default: () => null }))

test('requires a category and includes the chosen value in form data', async () => {
  const user = userEvent.setup()
  render(<I18nProvider locale="en"><FeedbackForm /></I18nProvider>)
  const category = screen.getByRole('button', { name: 'Category' })
  const form = category.closest('form')
  if (!form) throw new Error('Feedback form not found')
  expect(form.querySelector<HTMLInputElement>('[name="category"]')?.validity.valueMissing).toBe(true)
  await user.click(category)
  await user.click(screen.getByRole('option', { name: 'Problem' }))
  expect(new FormData(form).get('category')).toBe('problem')
})
