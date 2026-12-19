import { render, screen } from '@testing-library/react'
import { VacancyDetail } from './VacancyDetail'
import type { Vacancy } from './model'
jest.mock('@/i18n', () => ({ useTranslation: () => ({ t: (key: string) => key }) }))
const vacancy = { title: 'Role', company: 'Company', industry: 'Nature', workFormat: 'remote', experience: 'middle', salary: null, description: '', responsibilities: [], requirements: [], conditions: [], provenance: 'manual', sourceUrl: 'https://example.org/apply' } as unknown as Vacancy
test('shows a public source link without the obsolete notice', () => {
  render(<VacancyDetail vacancy={vacancy} />)
  expect(screen.getByRole('link', { name: 'applyLink' })).toHaveAttribute('href', 'https://example.org/apply')
  expect(screen.queryByText('notice')).not.toBeInTheDocument()
})
test('never links an unsafe legacy source', () => {
  render(<VacancyDetail vacancy={{ ...vacancy, sourceUrl: 'javascript:alert(1)' } as Vacancy} />)
  expect(screen.queryByRole('link', { name: 'applyLink' })).not.toBeInTheDocument()
})
