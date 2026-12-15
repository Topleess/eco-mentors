import { fireEvent, render, screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { FormSelect } from '@/components/forms/FormSelect'

const options = [
  { value: 'draft', label: 'Draft' },
  { value: 'archived', label: 'Archived', disabled: true },
  { value: 'published', label: 'Published' },
]

it('selects by keyboard, skips disabled rows, and returns focus on Escape without a new value', async () => {
  const user = userEvent.setup()
  const onChange = jest.fn()
  render(<FormSelect label="Status" options={options} defaultValue="draft" onChange={onChange} />)
  const trigger = screen.getByRole('button', { name: 'Status' })
  await user.tab()
  expect(trigger).toHaveFocus()
  await user.keyboard('{ArrowDown}')
  const menu = await screen.findByRole('listbox')
  expect(within(menu).getByRole('option', { name: 'Archived' })).toHaveAttribute('aria-disabled', 'true')
  await user.keyboard('{ArrowDown}{Enter}')
  await waitFor(() => expect(trigger).toHaveTextContent('Published'))
  expect(onChange).toHaveBeenLastCalledWith('published')
  await user.click(trigger)
  await user.keyboard('{Escape}')
  await waitFor(() => expect(trigger).toHaveFocus())
  expect(onChange).toHaveBeenCalledTimes(1)
})

it('preserves initial and chosen FormData values and excludes a disabled field', async () => {
  const user = userEvent.setup()
  const { rerender } = render(<form aria-label="Editor"><FormSelect name="status" label="Status" options={options} defaultValue="draft" /></form>)
  const data = (): FormData => new FormData(screen.getByRole<HTMLFormElement>('form', { name: 'Editor' }))
  expect(data().get('status')).toBe('draft')
  await user.click(screen.getByRole('button', { name: 'Status' }))
  await user.click(await screen.findByRole('option', { name: 'Published' }))
  expect(data().get('status')).toBe('published')
  rerender(<form aria-label="Editor"><FormSelect name="status" label="Status" options={options} disabled /></form>)
  expect(data().has('status')).toBe(false)
})

it('blocks required empty submission and identifies the field visually and to assistive technology', async () => {
  const user = userEvent.setup()
  const submit = jest.fn()
  render(<form onSubmit={event => { event.preventDefault(); submit() }}><FormSelect name="status" label="Status" options={options} placeholder="Choose" required /><button type="submit">Save</button></form>)
  const trigger = screen.getByRole('button', { name: 'Status' })
  expect(trigger).toHaveTextContent('Choose')
  await user.click(screen.getByRole('button', { name: 'Save' }))
  expect(submit).not.toHaveBeenCalled()
  await waitFor(() => expect(trigger).toHaveFocus())
  expect(trigger).toHaveAttribute('aria-invalid', 'true')
  expect(await screen.findByRole('alert')).toBeInTheDocument()
  await user.click(trigger)
  await user.click(await screen.findByRole('option', { name: 'Draft' }))
  await user.click(screen.getByRole('button', { name: 'Save' }))
  expect(submit).toHaveBeenCalledTimes(1)
  expect(trigger).not.toHaveAttribute('aria-invalid', 'true')
})

it('restores an uncontrolled initial option on a native form reset', async () => {
  const user = userEvent.setup()
  render(<form aria-label="Editor"><FormSelect label="Status" name="status" options={options} defaultValue="draft" /></form>)
  const trigger = screen.getByRole('button', { name: 'Status' })
  await user.click(trigger)
  await user.click(await screen.findByRole('option', { name: 'Published' }))
  expect(trigger).toHaveTextContent('Published')
  fireEvent.reset(screen.getByRole('form', { name: 'Editor' }))
  expect(trigger).toHaveTextContent('Draft')
})

it('opens an existing selection with Enter without submitting the enclosing form', async () => {
  const user = userEvent.setup()
  const submit = jest.fn()
  render(<form onSubmit={event => { event.preventDefault(); submit() }}><FormSelect label="Status" options={options} defaultValue="draft" /><button type="submit">Save</button></form>)
  const trigger = screen.getByRole('button', { name: 'Status' })
  await user.tab()
  expect(trigger).toHaveFocus()
  await user.keyboard('{Enter}')
  expect(submit).not.toHaveBeenCalled()
  expect(await screen.findByRole('listbox')).toBeInTheDocument()
  await user.keyboard('{End}{Enter}')
  await waitFor(() => expect(trigger).toHaveTextContent('Published'))
  expect(submit).not.toHaveBeenCalled()
})
