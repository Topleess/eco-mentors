import { readFileSync } from 'node:fs'

const source = (path: string): string => readFileSync(`src/${path}`, 'utf8')

it('inherits the same field foundation for review text, contact exchange and reporting dates', () => {
  expect(source('pages/reviews/new.tsx').match(/className="field min-h-24 resize-y"/g)).toHaveLength(3)
  expect(source('pages/mentor/requests/[id].tsx')).toContain('className="field" />')
  expect(source('features/analytics/AnalyticsDashboard.tsx')).toMatch(/type="date"\s+className="field field-date/)
})

it('shares the same menu and option styling between form and catalog selectors', () => {
  expect(source('components/forms/FormSelect.tsx')).toContain('field-menu-option')
  for (const component of ['components/mentors/MentorsFilters.tsx', 'components/mentors/MentorsSort.tsx', 'components/ui/FilterPill.tsx']) {
    expect(source(component)).toContain('field-menu-option')
  }
})

it('keeps rich-text and visible file inputs on the shared field styles', () => {
  expect(source('components/forms/Wysiwyg.tsx')).toContain('field-editor')
  expect(source('pages/admin/mentors/[id].tsx')).toContain('className="field-file"')
})
