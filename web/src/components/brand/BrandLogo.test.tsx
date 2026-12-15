import { render, screen } from '@testing-library/react'
import BrandLogo from './BrandLogo'

test('renders the two-color wordmark without a hyphen', () => {
  render(<BrandLogo />)
  const logo = screen.getByLabelText('ecomentors')
  expect(logo).toHaveTextContent('ecomentors')
  expect(screen.getByText('eco')).toHaveClass('text-brand-green')
  expect(screen.getByText('mentors')).toHaveClass('text-black')
})
