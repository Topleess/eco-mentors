import { fireEvent, render, screen, waitFor } from '@testing-library/react'
import { I18nProvider } from '@/i18n'
import { VacancyApplicationForm } from '@/features/vacancies/VacancyApplicationForm'
jest.mock('@/components/forms/Captcha', () => ({ __esModule: true, default: ({ onSuccess }: { onSuccess: (token: string) => void }) => <button type="button" onClick={() => onSuccess('token')}>captcha</button> }))
it('requires consent and submits a captcha-protected application', async () => {
  global.fetch = jest.fn().mockResolvedValueOnce({ ok: true, json: async () => ({ industries: [{ id: 'i', name: 'Industry' }], cities: [{ id: 'c', name: 'City' }] }) }).mockResolvedValueOnce({ ok: true, json: async () => ({ success: true }) })
  render(<I18nProvider locale="ru"><VacancyApplicationForm /></I18nProvider>)
  await screen.findByText('Industry')
  fireEvent.change(screen.getByLabelText('Название вакансии'), { target: { value: 'Engineer' } })
  fireEvent.change(screen.getByLabelText('Компания'), { target: { value: 'Company' } })
  fireEvent.change(screen.getByLabelText('Отрасль'), { target: { value: 'i' } })
  fireEvent.change(screen.getByLabelText('Город'), { target: { value: 'c' } })
  expect(Array.from((screen.getByLabelText('Опыт работы') as HTMLSelectElement).options).map(option => option.text)).toEqual(['Нет опыта', '1–3 года', '3–6 лет', '6+ лет'])
  fireEvent.change(screen.getByLabelText('Публичная ссылка на вакансию (необязательно)'), { target: { value: 'https://example.org/job' } })
  fireEvent.change(screen.getByLabelText('Контакт для связи'), { target: { value: 'private@example.org' } })
  fireEvent.click(screen.getByText('captcha'))
  expect(screen.getByRole('button', { name: 'Отправить заявку' })).toBeDisabled()
  fireEvent.click(screen.getByRole('checkbox'))
  fireEvent.click(screen.getByRole('button', { name: 'Отправить заявку' }))
  await waitFor(() => expect(screen.getByRole('status')).toHaveTextContent('Заявка отправлена'))
  expect(JSON.parse((global.fetch as jest.Mock).mock.calls[1][1].body)).toMatchObject({ experience: 'none', sourceUrl: 'https://example.org/job' })
  expect(global.fetch).toHaveBeenLastCalledWith('/api/vacancies/applications', expect.objectContaining({ method: 'POST', body: expect.stringContaining('"consent":true') }))
})

it('localizes the proposal form and uses the shared controls in English', async () => {
  global.fetch = jest.fn().mockResolvedValue({ ok: true, json: async () => ({ industries: [{ id: 'i', name: 'Industry option' }], cities: [] }) })
  render(<I18nProvider locale="en"><VacancyApplicationForm /></I18nProvider>)
  await screen.findByRole('option', { name: 'Industry option' })
  expect(Array.from((screen.getByLabelText('Experience') as HTMLSelectElement).options).map(option => option.text)).toEqual(['No experience', '1–3 years of experience', '3–6 years', '6+ years'])
  expect(screen.getByLabelText('Public vacancy link (optional)')).toBeInTheDocument()
  expect(screen.getByLabelText('Job title')).toHaveClass('field', 'min-h-11')
  expect(screen.getByLabelText('Experience')).toHaveClass('pr-9')
  expect(screen.getByRole('button', { name: 'Send for review' })).toBeDisabled()
})
