import { render, screen } from '@testing-library/react'
import MentorPortrait from '@/components/ui/MentorPortrait'

it('fills the public profile photo panel when requested', () => {
  render(<MentorPortrait mentor={{ mentorId: '123', slug: 'test', name: 'Test Mentor', job: 'Engineer', workplace: 'Org', photoStyle: 'frame', updatedAt: '' }} imageFit="cover" photoInsetClassName="inset-0" />)
  const image = screen.getByRole('img')
  expect(image).toHaveStyle({ objectFit: 'cover' })
  expect(image.parentElement).toHaveClass('inset-0')
})

it.each(['hero', 'frame'] as const)('fits the whole %s photo inside the existing profile panel', (photoStyle) => {
  render(<MentorPortrait mentor={{ mentorId: '123', slug: 'test', name: 'Test Mentor', job: 'Engineer', workplace: 'Org', photoStyle, updatedAt: '' }} />)
  const image = screen.getByRole('img')
  expect(image).toHaveStyle({ objectFit: 'contain' })
  expect(image.parentElement).not.toHaveClass('aspect-square')
})
