import { render, screen } from '@testing-library/react'
import MentorPortrait from '@/components/ui/MentorPortrait'

it.each(['hero', 'frame'] as const)('fits the whole %s photo inside the existing profile panel', (photoStyle) => {
  render(<MentorPortrait mentor={{ mentorId: '123', slug: 'test', name: 'Test Mentor', job: 'Engineer', workplace: 'Org', photoStyle, updatedAt: '' }} />)
  const image = screen.getByRole('img')
  expect(image).toHaveStyle({ objectFit: 'contain' })
  expect(image.parentElement).not.toHaveClass('aspect-square')
})
