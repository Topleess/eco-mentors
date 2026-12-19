import { fireEvent, render, screen } from '@testing-library/react'
import { CreatableDictionarySelect } from './CreatableDictionarySelect'
import type { DictionaryEntry } from './model'

jest.mock('@/i18n', () => ({ useTranslation: () => ({ t: (key: string) => key }) }))

const legacy: DictionaryEntry = { id: 'legacy', slug: 'legacy', name: '\tНефть  и\tгаз ', active: false, version: 1, updatedAt: '' }
const active: DictionaryEntry = { ...legacy, id: 'active', slug: 'active', name: 'Нефть и газ', active: true }

function open(items: DictionaryEntry[], value = '') {
  const onChange = jest.fn()
  render(<CreatableDictionarySelect label="Industry" kind="industries" items={items} value={value} onChange={onChange} onCreated={jest.fn()} onPending={jest.fn()} />)
  const trigger = screen.getByRole('button', { name: 'Industry' })
  fireEvent.click(trigger)
  const search = screen.getByRole('combobox')
  fireEvent.change(search, { target: { value: '  нефть   и газ ' } })
  return { trigger, search, onChange }
}

test('selects the active normalized match even when the inactive entry sorts first', () => {
  const { search, onChange } = open([legacy, active])
  expect(screen.getByRole('option', { name: active.name })).toHaveAttribute('aria-disabled', 'false')
  expect(screen.queryByRole('option', { name: /add/ })).not.toBeInTheDocument()
  fireEvent.keyDown(search, { key: 'Enter' })
  expect(onChange).toHaveBeenCalledTimes(1)
  expect(onChange).toHaveBeenCalledWith(active.id)
})

test('keeps the saved inactive assignment visible while offering its active counterpart', () => {
  const { trigger, onChange } = open([active, legacy], legacy.id)
  expect(trigger).toHaveTextContent('(inactive)')
  const current = screen.getByRole('option', { name: /inactiveChoice/, selected: true })
  expect(current).toHaveAttribute('aria-disabled', 'true')
  fireEvent.click(current)
  expect(onChange).not.toHaveBeenCalled()
  fireEvent.click(screen.getByRole('option', { name: active.name }))
  expect(onChange).toHaveBeenCalledWith(active.id)
})

test('does not offer to recreate an inactive-only normalized match', () => {
  const { search, onChange } = open([legacy])
  expect(screen.getByRole('option', { name: /inactiveChoice/ })).toHaveAttribute('aria-disabled', 'true')
  expect(screen.queryByRole('option', { name: /add/ })).not.toBeInTheDocument()
  fireEvent.keyDown(search, { key: 'Enter' })
  expect(onChange).not.toHaveBeenCalled()
})

it('keeps a retired assignment readable without offering it in new industry choices', async () => {
  const { VacancyEditor } = await import('./VacancyEditor')
  const { vacancyFixtures } = await import('./fixtures')
  render(<VacancyEditor vacancy={{ ...vacancyFixtures[0], industryId: legacy.id, industry: 'Retired industry' }} dictionaries={{ industries: [active], cities: [] }} onSave={jest.fn()} onCancel={jest.fn()} />)
  const trigger = screen.getByRole('button', { name: 'industry' })
  expect(trigger).toHaveTextContent('Retired industry (inactive)')
  fireEvent.click(trigger)
  expect(screen.getByRole('option', { name: 'Retired industry — inactiveChoice', selected: true })).toHaveAttribute('aria-disabled', 'true')
  expect(screen.getByRole('option', { name: active.name })).toHaveAttribute('aria-disabled', 'false')
})
