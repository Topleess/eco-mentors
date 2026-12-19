import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { I18nProvider } from '@/i18n'
import { VacancyCatalog } from '@/features/vacancies/VacancyCatalog'
import { vacancyFixtures } from '@/features/vacancies/fixtures'

it('uses exact persisted IDs for legacy archived and published counts, excluding drafts', async () => {
  const user = userEvent.setup()
  const [first, second, third] = vacancyFixtures
  const vacancies = [
    { ...first, status: 'published' as const, industryId: 'old-a', industry: 'Same name' },
    { ...second, status: 'archived' as const, industryId: 'old-a', industry: 'Same name' },
    { ...third, status: 'draft' as const, industryId: 'draft-only', industry: 'Draft industry' },
    { ...third, id: 'other', title: 'Different identity', status: 'published' as const, industryId: 'old-b', industry: 'Same name' },
  ]
  render(<I18nProvider locale="en"><VacancyCatalog vacancies={vacancies} industries={[{ id: 'approved', name: 'Approved' }]} /></I18nProvider>)
  await user.click(screen.getByRole('button', { name: 'Industry' }))
  expect(screen.queryByRole('button', { name: /Draft industry/ })).not.toBeInTheDocument()
  expect(screen.getByRole('button', { name: 'Approved 0' })).toBeInTheDocument()
  await user.click(screen.getByRole('button', { name: 'Same name 2' }))
  expect(screen.getByText(first.title)).toBeInTheDocument()
  expect(screen.getByText(second.title)).toBeInTheDocument()
  expect(screen.queryByText('Different identity')).not.toBeInTheDocument()
  expect(screen.getByRole('status')).toHaveTextContent('2')
})
