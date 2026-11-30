import { render, screen, fireEvent, waitFor } from '@testing-library/react'
import { I18nProvider } from '@/i18n'
import Wysiwyg from '@/components/forms/Wysiwyg'

it('renders real rich-text editor controls in Russian without changing document content', async () => {
  const onUpdate = jest.fn()
  render(<I18nProvider locale="ru"><Wysiwyg content="<p>Original content</p>" onUpdate={onUpdate} /></I18nProvider>)
  expect(await screen.findByTitle('Полужирный')).toBeInTheDocument()
  expect(screen.getByTitle('Маркированный список')).toBeInTheDocument()
  expect(screen.getByText('Original content')).toBeInTheDocument()
  expect(onUpdate).not.toHaveBeenCalled()
})

it('shows an example only while the real editor is empty', async () => {
  const { container } = render(<Wysiwyg content="" onUpdate={() => {}} placeholder="Расскажите о своём опыте" />)
  const example = await screen.findByText('Расскажите о своём опыте')
  expect(example).toHaveClass('whitespace-pre-line', 'col-start-1', 'row-start-1')
  expect(example).not.toHaveClass('absolute')
  const editor = container.querySelector('[contenteditable="true"]') as HTMLElement
  // The grid item and editable itself must both stretch over the example, including its padding.
  expect(editor.parentElement).toHaveClass('grid')
  expect(editor).toHaveClass('h-full', 'px-4', 'py-3')
  expect(editor).not.toHaveClass('my-3', 'mx-4')
  fireEvent.input(editor, { target: { innerHTML: '<p>Привет</p>' } })
  await waitFor(() => expect(screen.queryByText('Расскажите о своём опыте')).not.toBeInTheDocument())
})
