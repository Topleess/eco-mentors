import { render, screen, waitFor, fireEvent } from '@testing-library/react'
import { useState } from 'react'
import Wysiwyg from '@/components/forms/Wysiwyg'

it('does not overlay an example on initial nonempty content after editor hydration', async () => {
  const onUpdate = jest.fn()
  render(<Wysiwyg content="<p>Existing biography</p>" placeholder="Example biography" onUpdate={onUpdate} />)
  expect(await screen.findByText('Existing biography')).toBeInTheDocument()
  await waitFor(() => expect(screen.queryByText('Example biography')).not.toBeInTheDocument())
  expect(onUpdate).not.toHaveBeenCalled()
})

it('replaces externally loaded content without emitting an edit', async () => {
  const onUpdate = jest.fn()
  const view = render(<Wysiwyg content="" placeholder="Example biography" onUpdate={onUpdate} />)
  await screen.findByText('Example biography')
  view.rerender(<Wysiwyg content="<p>Loaded biography</p>" placeholder="Example biography" onUpdate={onUpdate} />)
  expect(await screen.findByText('Loaded biography')).toBeInTheDocument()
  expect(screen.queryByText('Example biography')).not.toBeInTheDocument()
  expect(onUpdate).not.toHaveBeenCalled()
})

it('keeps controlled edits without restoring stale content', async () => {
  const updates = jest.fn()
  function Controlled() {
    const [content, setContent] = useState('<p>Existing biography</p>')
    return <Wysiwyg content={content} placeholder="Example biography" onUpdate={editor => { updates(editor.getHTML()); setContent(editor.getHTML()) }} />
  }
  const { container } = render(<Controlled />)
  await screen.findByText('Existing biography')
  const editor = container.querySelector('[contenteditable="true"]') as HTMLElement
  fireEvent.input(editor, { target: { innerHTML: '<p>Updated biography</p>' } })
  await waitFor(() => expect(updates).toHaveBeenCalledWith('<p>Updated biography</p>'))
  expect(screen.getByText('Updated biography')).toBeInTheDocument()
  expect(screen.queryByText('Example biography')).not.toBeInTheDocument()
})
