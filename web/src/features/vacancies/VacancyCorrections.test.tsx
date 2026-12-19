import { render, screen, within } from '@testing-library/react'
import { I18nProvider } from '@/i18n'
import { VacancyCard } from './VacancyCard'
import { CreatableDictionarySelect } from './CreatableDictionarySelect'
import { vacancyFixtures } from './fixtures'

test('catalog cards do not display the standalone sample provenance label', () => {
  render(<I18nProvider locale="ru"><VacancyCard vacancy={vacancyFixtures[0]} /></I18nProvider>)
  expect(screen.queryByText('Учебный пример')).not.toBeInTheDocument()
  expect(screen.queryByText(/вымышленная вакансия/i)).not.toBeInTheDocument()
})

test.each([['Отрасль', 'industries'], ['Город', 'cities']] as const)('%s uses the platform chevron', (label, kind) => {
  render(<I18nProvider locale="ru"><CreatableDictionarySelect label={label} kind={kind} items={[]} value="" onChange={() => {}} onCreated={() => {}} onPending={() => {}} /></I18nProvider>)
  const button = screen.getByRole('button', { name: label })
  expect(button.querySelector('svg path')).toHaveAttribute('d', 'M1 1l3.5 3.5L8 1')
  expect(within(button).queryByText('⌄')).not.toBeInTheDocument()
})
