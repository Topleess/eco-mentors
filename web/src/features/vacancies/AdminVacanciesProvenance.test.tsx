import { render, screen, within } from '@testing-library/react'
import { I18nProvider } from '@/i18n'
import { AdminVacanciesPage } from './AdminVacanciesPage'
import { vacancyFixtures } from './fixtures'
import { loadAdminVacancies } from './api'

jest.mock('./api', () => ({ loadAdminVacancies: jest.fn() }))
jest.mock('./VacancyAdminShell', () => ({ VacancyAdminShell: ({ children }: { children: React.ReactNode }) => <>{children}</> }))

test('admin list omits the separate synthetic provenance badge', async () => {
  ;(loadAdminVacancies as jest.Mock).mockResolvedValue([vacancyFixtures[0]])
  render(<I18nProvider locale="ru"><AdminVacanciesPage /></I18nProvider>)
  const row = (await screen.findByText(vacancyFixtures[0].title)).closest('tr')!
  expect(within(row).queryByText(/учебный пример|вымышленная вакансия/i)).not.toBeInTheDocument()
})
