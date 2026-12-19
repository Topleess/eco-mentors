import { render, screen, within } from '@testing-library/react'
import { I18nProvider } from '@/i18n'
import { VacancyCatalog } from '@/features/vacancies/VacancyCatalog'
import { vacancyFixtures } from '@/features/vacancies/fixtures'
import Vacancies, { getServerSideProps } from '@/pages/vacancies'
import userEvent from '@testing-library/user-event'
import { getGoApiClient } from '@/lib/go-api-client'

jest.mock('@/lib/go-api-client', () => ({ getGoApiClient: jest.fn() }))

it.each([['ru', 'В архиве'], ['en', 'Archived']] as const)('shows archived records without a broken detail link in %s', (locale, label) => {
  const published = { ...vacancyFixtures[0], status: 'published' as const }
  const archived = { ...vacancyFixtures[1], status: 'archived' as const }
  const draft = { ...vacancyFixtures[2], status: 'draft' as const }
  render(<I18nProvider locale={locale}><VacancyCatalog vacancies={[published, archived, draft]} industries={[]} /></I18nProvider>)
  const card = screen.getByText(archived.title).closest('article')!
  expect(within(card).getByText(label)).toBeInTheDocument()
  expect(within(card).queryByRole('link')).not.toBeInTheDocument()
  expect(screen.getByRole('link', { name: published.title })).toHaveAttribute('href', `/vacancies/${published.slug}`)
  expect(screen.queryByText(draft.title)).not.toBeInTheDocument()
})

it('passes published and archived vacancies from the public API, but never drafts', async () => {
  const vacancies = vacancyFixtures.slice(0, 3).map((v, i) => ({ ...v, status: (['published', 'archived', 'draft'] as const)[i] }))
  ;(getGoApiClient as jest.Mock).mockReturnValue({ request: jest.fn().mockResolvedValue({ vacancies, industries: [] }) })
  const result = await getServerSideProps({ res: { setHeader: jest.fn() } })
  expect(result.props.vacancies.map(v => v.status)).toEqual(['published', 'archived'])
})

it('filters published and archived legacy vacancies by persisted industry ID alongside approved choices', async () => {
  const user = userEvent.setup()
  const [first, second] = vacancyFixtures
  const vacancies = [
    { ...first, status: 'published' as const, industryId: 'esg', industry: 'esg ' },
    { ...second, status: 'published' as const, industryId: 'legacy', industry: 'Legacy industry' },
  ]
  const industries = [{ id: 'esg', name: 'ESG' }, { id: 'oil', name: 'Нефть и газ' }]
  ;(getGoApiClient as jest.Mock).mockReturnValue({ request: jest.fn().mockResolvedValue({ vacancies, industries }) })
  const result = await getServerSideProps({ res: { setHeader: jest.fn() } })
  render(<I18nProvider locale="en"><Vacancies {...result.props} /></I18nProvider>)
  expect(screen.getByRole('link', { name: second.title })).toBeInTheDocument()
  await user.click(screen.getByRole('button', { name: 'Industry' }))
  expect(screen.getByRole('button', { name: /Нефть и газ/ })).toBeInTheDocument()
  await user.click(screen.getByRole('button', { name: /Legacy industry.*1/ }))
  expect(screen.getByRole('link', { name: second.title })).toBeInTheDocument()
  expect(screen.queryByRole('link', { name: first.title })).not.toBeInTheDocument()
  await user.click(screen.getByRole('button', { name: 'Industry' }))
  await user.click(screen.getByRole('button', { name: /ESG/ }))
  expect(screen.getByRole('link', { name: first.title })).toBeInTheDocument()
  expect(screen.queryByRole('link', { name: second.title })).not.toBeInTheDocument()
})
