import { fireEvent, render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { I18nProvider } from '@/i18n'
import { VacancyApplicationForm } from '@/features/vacancies/VacancyApplicationForm'
jest.mock('@/components/forms/Captcha', () => ({ __esModule: true, default: ({ onSuccess }: { onSuccess: (token: string) => void }) => <button type="button" onClick={() => onSuccess('token')}>captcha</button> }))
it('requires consent and submits selected and default values', async () => {
  const user = userEvent.setup()
  global.fetch = jest.fn().mockResolvedValueOnce({ ok: true, json: async () => ({ industries: [{ id: 'i', name: 'Industry' }], cities: [{ id: 'c', name: 'City' }] }) }).mockResolvedValueOnce({ ok: true, json: async () => ({ success: true }) })
  render(<I18nProvider locale="ru"><VacancyApplicationForm /></I18nProvider>)
  await waitFor(() => expect(global.fetch).toHaveBeenCalled())
  fireEvent.change(screen.getByLabelText('Название вакансии'), { target: { value: 'Engineer' } })
  fireEvent.change(screen.getByLabelText('Компания'), { target: { value: 'Company' } })
  await user.click(screen.getByRole('button', { name: 'Отрасль' }))
  await user.click(await screen.findByRole('option', { name: 'Industry' }))
  await user.click(screen.getByRole('button', { name: 'Город' }))
  await user.click(screen.getByRole('option', { name: 'City' }))
  fireEvent.change(screen.getByLabelText('Публичная ссылка на вакансию (необязательно)'), { target: { value: 'https://example.org/job' } })
  fireEvent.change(screen.getByLabelText('Контакт для связи'), { target: { value: 'private@example.org' } })
  fireEvent.click(screen.getByText('captcha'))
  expect(screen.getByRole('button', { name: 'Отправить заявку' })).toBeDisabled()
  fireEvent.click(screen.getByRole('checkbox'))
  await user.click(screen.getByRole('button', { name: 'Отправить заявку' }))
  await waitFor(() => expect(screen.getByRole('status')).toHaveTextContent('Заявка отправлена'))
  expect(JSON.parse((global.fetch as jest.Mock).mock.calls[1][1].body)).toMatchObject({ industryId: 'i', cityId: 'c', workFormat: 'office', experience: 'none', employment: 'fullTime', sourceUrl: 'https://example.org/job', consent: true })
})

it('localizes the shared experience options in English', async () => {
  const user = userEvent.setup()
  global.fetch = jest.fn().mockResolvedValue({ ok: true, json: async () => ({ industries: [], cities: [] }) })
  render(<I18nProvider locale="en"><VacancyApplicationForm /></I18nProvider>)
  await user.click(screen.getByRole('button', { name: 'Experience' }))
  expect(screen.getAllByRole('option').map(option => option.textContent)).toEqual(['No experience', '1–3 years of experience', '3–6 years', '6+ years'])
  expect(screen.getByLabelText('Public vacancy link (optional)')).toBeInTheDocument()
  expect(screen.getByLabelText('Job title')).toHaveClass('field', 'min-h-11')
  expect(screen.getByRole('button', { name: 'Send for review' })).toBeDisabled()
})