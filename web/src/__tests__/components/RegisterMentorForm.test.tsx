import { render, screen, fireEvent, waitFor, act, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import RegisterMentorForm from '@/components/forms/RegisterMentorForm'

// Mock Turnstile component (forwardRef so the widget's reset() is callable)
const mockTurnstileReset = jest.fn()
let mockExpire: () => void
let mockSuccess: (token: string) => void
jest.mock('@marsidev/react-turnstile', () => {
  const react = jest.requireActual('react')
  return {
    __esModule: true,
    Turnstile: react.forwardRef(function MockTurnstile(
      { onSuccess, onExpire }: { onSuccess: (token: string) => void; onExpire: () => void },
      ref: React.Ref<{ reset: () => void }>
    ) {
      mockExpire = onExpire
      mockSuccess = onSuccess
      react.useImperativeHandle(ref, () => ({ reset: mockTurnstileReset }))
      return (
        <button
          type="button"
          data-testid="turnstile"
          onClick={() => onSuccess?.('mock-turnstile-token')}
        >
          Complete Turnstile
        </button>
      )
    }),
  }
})

// Mock react-select to avoid issues with portal rendering
jest.mock('react-select', () => ({
  __esModule: true,
  default: function MockSelect({
    options,
    onChange,
    value,
  }: {
    options: Array<{ label: string; options: Array<{ value: string; label: string }> }>
    onChange: (selected: Array<{ value: string; label: string }>) => void
    value: Array<{ value: string; label: string }>
  }) {
    return (
      <div data-testid="tags-select">
        {options.flatMap((group) => group.options).map((option) => (
          <button
            key={option.value}
            type="button"
            onClick={() => {
              const isSelected = value.some((v) => v.value === option.value)
              if (isSelected) {
                onChange(value.filter((v) => v.value !== option.value))
              } else if (value.length < 5) {
                onChange([...value, option])
              }
            }}
          >
            {option.label} {value.some((v) => v.value === option.value) && '✓'}
          </button>
        ))}
      </div>
    )
  },
}))

// Mock Wysiwyg editor
jest.mock('@/components/forms/Wysiwyg', () => ({
  __esModule: true,
  default: function MockWysiwyg({
    content,
    onUpdate,
    placeholder,
  }: {
    content: string
    placeholder?: string
    onUpdate: (editor: { getHTML: () => string }) => void
  }) {
    return (
      <textarea
        value={content}
        placeholder={placeholder}
        onChange={(e) => onUpdate({ getHTML: () => e.target.value })}
        data-testid="wysiwyg"
      />
    )
  },
}))

describe('RegisterMentorForm', () => {
  const mockOnSubmit = jest.fn()

  beforeEach(() => {
    jest.clearAllMocks()
  })

  it('makes help tooltip triggers keyboard focusable', () => {
    render(<RegisterMentorForm isLoading={false} isError={false} onSubmit={mockOnSubmit} />)
    const triggers = document.querySelectorAll('[data-tooltip-id]')
    expect(triggers.length).toBeGreaterThan(0)
    triggers.forEach((trigger) => expect(trigger).toHaveAttribute('tabindex', '0'))
  })

  it('shows the email label without the private-use parenthetical', () => {
    render(<RegisterMentorForm isLoading={false} isError={false} onSubmit={mockOnSubmit} />)
    expect(screen.getByLabelText(/^Email address\s*\*?$/i)).toBeInTheDocument()
  })

  it('submits a completed registration with the server-required Free price', async () => {
    const user = userEvent.setup()
    render(<RegisterMentorForm isLoading={false} isError={false} onSubmit={mockOnSubmit} />)
    await user.type(screen.getByLabelText(/First and last name/i), 'Jane Doe')
    await user.type(screen.getByRole('textbox', { name: /Email address/i }), 'jane@example.com')
    await user.type(screen.getByLabelText(/Job title/i), 'Engineer')
    await user.type(screen.getByLabelText(/Organization/i), 'Acme')
    await user.click(screen.getByRole('button', { name: /Experience/i }))
    await user.click(screen.getByRole('option', { name: '10+ years' }))
    await user.click(screen.getByRole('button', { name: /Biodiversity and rare species/i }))
    const editors = screen.getAllByTestId('wysiwyg')
    await user.type(editors[0], 'About me')
    await user.type(editors[1], 'How I help')
    await user.type(screen.getByLabelText(/Competencies and tools/i), 'Ecology')
    await user.upload(screen.getByLabelText(/Mentor photo/i), new File(['photo'], 'photo.png', { type: 'image/png' }))
    expect(await screen.findByAltText(/preview/i)).toHaveClass('object-contain')
    await user.click(screen.getByTestId('turnstile'))
    await user.click(screen.getByRole('button', { name: /Create my profile/i }))
    expect(mockOnSubmit).not.toHaveBeenCalled()
    await user.click(screen.getByRole('checkbox', { name: /privacy policy/i }))
    await user.click(screen.getByRole('button', { name: /Create my profile/i }))
    expect(mockOnSubmit).not.toHaveBeenCalled()
    await user.click(screen.getByRole('checkbox', { name: /publish my profile/i }))
    await user.click(screen.getByRole('button', { name: /Create my profile/i }))
    const dialog = await screen.findByRole('dialog', { name: /confirm your email/i })
    expect(dialog).toHaveTextContent('jane@example.com')
    const cancel = within(dialog).getByRole('button', { name: /cancel/i })
    const confirm = within(dialog).getByRole('button', { name: /confirm and send/i })
    expect(cancel).toHaveFocus()
    await user.tab({ shift: true })
    expect(confirm).toHaveFocus()
    await user.tab()
    expect(cancel).toHaveFocus()
    expect(mockOnSubmit).not.toHaveBeenCalled()
    await user.click(within(dialog).getByRole('button', { name: /cancel/i }))
    await waitFor(() => expect(screen.getByRole('button', { name: /Create my profile/i })).toHaveFocus())
    expect(mockOnSubmit).not.toHaveBeenCalled()
    await user.click(screen.getByRole('button', { name: /Create my profile/i }))
    const secondDialog = await screen.findByRole('dialog')
    act(() => mockExpire())
    expect(within(secondDialog).getByRole('button', { name: /confirm and send/i })).toBeDisabled()
    expect(within(secondDialog).getByRole('status')).toHaveTextContent(/cancel.*verification/i)
    expect(within(secondDialog).getByRole('button', { name: /cancel/i })).toHaveFocus()
    expect(within(secondDialog).getByText('jane@example.com')).toHaveClass('ph-no-capture')
    await user.click(within(secondDialog).getByRole('button', { name: /confirm and send/i }))
    expect(mockOnSubmit).not.toHaveBeenCalled()
    await user.keyboard('{Escape}')
    expect(screen.queryByRole('dialog')).not.toBeInTheDocument()
    await waitFor(() => expect(screen.getByRole('textbox', { name: /Email address/i })).toHaveFocus())
    act(() => mockSuccess('fresh-token'))
    await user.click(screen.getByRole('button', { name: /Create my profile/i }))
    const thirdDialog = await screen.findByRole('dialog')
    await user.click(within(thirdDialog).getByRole('button', { name: /confirm and send/i }))
    await waitFor(() => expect(mockOnSubmit).toHaveBeenCalledWith(expect.objectContaining({ price: 'Free', captchaToken: 'fresh-token', privacyConsent: true, publishConsent: true })))
  })

  it.each(['taken', 'reserved'] as const)('blocks confirmation and offers recovery when a late username check returns %s', async (reason) => {
    let resolveCheck!: (response: Response) => void
    const originalFetch = global.fetch
    global.fetch = jest.fn(() => new Promise<Response>((resolve) => { resolveCheck = resolve })) as jest.Mock
    try {
      const user = userEvent.setup()
      render(<RegisterMentorForm isLoading={false} isError={false} onSubmit={mockOnSubmit} />)
      await user.type(screen.getByLabelText(/First and last name/i), 'Jane Doe')
      await user.type(screen.getByRole('textbox', { name: /Email address/i }), 'jane@example.com')
      await user.type(screen.getByLabelText(/Job title/i), 'Engineer')
      await user.type(screen.getByLabelText(/Organization/i), 'Acme')
      await user.click(screen.getByRole('button', { name: /Experience/i }))
    await user.click(screen.getByRole('option', { name: '10+ years' }))
      await user.click(screen.getByRole('button', { name: /Biodiversity and rare species/i }))
      const editors = screen.getAllByTestId('wysiwyg')
      await user.type(editors[0], 'About me')
      await user.type(editors[1], 'How I help')
      await user.type(screen.getByLabelText(/Competencies and tools/i), 'Ecology')
      await user.upload(screen.getByLabelText(/Mentor photo/i), new File(['photo'], 'photo.png', { type: 'image/png' }))
      await user.click(screen.getByRole('checkbox', { name: /privacy policy/i }))
      await user.click(screen.getByRole('checkbox', { name: /publish my profile/i }))
      await user.click(screen.getByTestId('turnstile'))
      await waitFor(() => expect(global.fetch).toHaveBeenCalled())
      await user.click(screen.getByRole('button', { name: /Create my profile/i }))
      const dialog = await screen.findByRole('dialog')
      expect(within(dialog).getByRole('button', { name: /confirm and send/i })).toBeDisabled()
      await act(async () => resolveCheck({ ok: true, json: async () => ({ available: false, username: 'jane-doe', reason }) } as Response))
      expect(within(dialog).getByRole('button', { name: /confirm and send/i })).toBeDisabled()
      expect(within(dialog).getByRole('status')).toHaveTextContent(reason === 'taken' ? /taken/i : /reserved/i)
      expect(mockOnSubmit).not.toHaveBeenCalled()
      await user.click(within(dialog).getByRole('button', { name: /cancel/i }))
      expect(screen.queryByRole('dialog')).not.toBeInTheDocument()
      const username = screen.getByLabelText(/profile link/i)
      await user.clear(username)
      await user.type(username, 'jane-new')
      await waitFor(() => expect(global.fetch).toHaveBeenCalledWith(expect.stringContaining('jane-new'), expect.anything()))
      await act(async () => resolveCheck({ ok: true, json: async () => ({ available: true, username: 'jane-new' }) } as Response))
      await user.click(screen.getByRole('button', { name: /Create my profile/i }))
      const recoveredDialog = await screen.findByRole('dialog')
      await user.click(within(recoveredDialog).getByRole('button', { name: /confirm and send/i }))
      expect(mockOnSubmit).toHaveBeenCalledWith(expect.objectContaining({ username: 'jane-new' }))
    } finally {
      global.fetch = originalFetch
    }
  })

  it('tracks the section currently in view rather than the first incomplete section', () => {
    render(<RegisterMentorForm isLoading={false} isError={false} onSubmit={mockOnSubmit} />)
    const ids = ['reg-contact', 'reg-profile', 'reg-expertise', 'reg-scheduling']
    ids.forEach((id, index) => {
      jest.spyOn(document.getElementById(id)!, 'getBoundingClientRect').mockReturnValue({ top: (index - 2) * 500 } as DOMRect)
    })
    fireEvent.scroll(window)
    expect(screen.getByRole('link', { name: /Your expertise/i })).toHaveAttribute('aria-current', 'location')
    expect(screen.getByRole('link', { name: /Contact details/i })).not.toHaveAttribute('aria-current')
  })

  it('offers examples in both rich text fields', () => {
    render(<RegisterMentorForm isLoading={false} isError={false} onSubmit={mockOnSubmit} />)
    const editors = screen.getAllByTestId('wysiwyg')
    expect(editors[0]).toHaveAttribute('placeholder', expect.stringContaining('experience'))
    expect(editors[1]).toHaveAttribute('placeholder', expect.stringContaining('help'))
  })

  it('renders all required form fields', () => {
    render(<RegisterMentorForm isLoading={false} isError={false} onSubmit={mockOnSubmit} />)

    expect(screen.getByLabelText(/First and last name/i)).toBeInTheDocument()
    expect(screen.getByRole('textbox', { name: /Email address/i })).toBeInTheDocument()
    expect(screen.getByLabelText(/Additional contact/i)).toBeInTheDocument()
    expect(screen.getByLabelText(/Job title/i)).toBeInTheDocument()
    expect(screen.getByLabelText(/Organization/i)).toBeInTheDocument()
    expect(screen.getByLabelText(/Experience/i)).toBeInTheDocument()
    expect(screen.queryByRole('group', { name: /Price per one-hour session/i })).not.toBeInTheDocument()
    // Tags field uses Controller-wrapped Select, so check for label text instead
    expect(screen.getByText(/Mentoring topics/i)).toBeInTheDocument()
    // Wysiwyg fields also use Controller, check for label text
    expect(screen.getByText(/About me/i)).toBeInTheDocument()
    expect(screen.getByText(/How I can help/i)).toBeInTheDocument()
    expect(screen.getByLabelText(/Competencies and tools/i)).toBeInTheDocument()
    expect(screen.getByLabelText(/Mentor photo/i)).toBeInTheDocument()
  })

  it('renders the section progress rail with the magic-link helper text', () => {
    render(<RegisterMentorForm isLoading={false} isError={false} onSubmit={mockOnSubmit} />)

    const rail = screen.getByRole('navigation', { name: /form sections/i })
    expect(rail).toBeInTheDocument()
    expect(rail).toHaveTextContent('Contact details')
    expect(rail).toHaveTextContent('Your profile')
    expect(rail).toHaveTextContent('Your expertise')
    expect(rail).toHaveTextContent('Scheduling')
    expect(screen.getByText(/no password to remember/i)).toBeInTheDocument()
  })

  it('renders optional calendar URL field', () => {
    render(<RegisterMentorForm isLoading={false} isError={false} onSubmit={mockOnSubmit} />)

    expect(screen.getByLabelText(/Meeting booking link/i)).toBeInTheDocument()
  })

  // The API binds calendarUrl with its https_url tag, so anything it would
  // reject has to fail here rather than come back as a 400. The two whitespace
  // cases are the ones new URL() alone lets through: they are trimmed, so they
  // reach the API in a shape the tag accepts.
  it.each([
    ['http://calendly.com/john', false],
    ['javascript:alert(1)', false],
    ['not-a-url', false],
    ['https://user:pass@calendly.com/john', false],
    ['https://calendly.com/john', true],
    ['https://calendly.com/john ', true],
    [' https://calendly.com/john', true],
  ])('accepts %s as a calendar URL: %s', async (value, accepted) => {
    render(<RegisterMentorForm isLoading={false} isError={false} onSubmit={mockOnSubmit} />)

    await act(async () => {
      fireEvent.change(screen.getByLabelText(/Meeting booking link/i), {
        target: { value },
      })
      fireEvent.click(screen.getByTestId('turnstile'))
    })
    await act(async () => {
      fireEvent.click(screen.getByRole('button', { name: /Create my profile/i }))
    })

    const error = screen.queryByText(/must be a valid https:\/\/ URL/i)
    if (accepted) {
      expect(error).not.toBeInTheDocument()
    } else {
      expect(error).toBeInTheDocument()
    }
  })

  it('renders submit button', () => {
    render(<RegisterMentorForm isLoading={false} isError={false} onSubmit={mockOnSubmit} />)

    expect(screen.getByRole('button', { name: /Create my profile/i })).toBeInTheDocument()
  })

  it('disables submit button when isLoading is true', () => {
    render(<RegisterMentorForm isLoading={true} isError={false} onSubmit={mockOnSubmit} />)

    expect(screen.getByRole('button', { name: /Submitting/i })).toBeDisabled()
  })

  it('displays error message when isError is true', () => {
    render(<RegisterMentorForm isLoading={false} isError={true} onSubmit={mockOnSubmit} />)

    expect(screen.getByText(/Something went wrong/i)).toBeInTheDocument()
  })

  it('resets the Turnstile widget when a submission fails (fresh token on retry)', () => {
    // The single-use captcha token is consumed even on recoverable failures
    // (e.g. a username taken between the live check and submit), so the widget
    // must reset so a retry sends a new token.
    const { rerender } = render(
      <RegisterMentorForm isLoading={false} isError={false} onSubmit={mockOnSubmit} />
    )
    expect(mockTurnstileReset).not.toHaveBeenCalled()

    rerender(<RegisterMentorForm isLoading={false} isError={true} onSubmit={mockOnSubmit} />)

    expect(mockTurnstileReset).toHaveBeenCalled()
  })

  it('shows validation error for empty required fields on submit', async () => {
    render(<RegisterMentorForm isLoading={false} isError={false} onSubmit={mockOnSubmit} />)

    // Complete the captcha to enable submit button
    await act(async () => {
      fireEvent.click(screen.getByTestId('turnstile'))
    })

    const submitButton = screen.getByRole('button', { name: /Create my profile/i })

    await act(async () => {
      fireEvent.click(submitButton)
    })

    // Form should not be submitted when fields are empty
    await waitFor(() => {
      expect(mockOnSubmit).not.toHaveBeenCalled()
    })
  })

  it('shows error for missing profile picture', async () => {
    const user = userEvent.setup()
    render(<RegisterMentorForm isLoading={false} isError={false} onSubmit={mockOnSubmit} />)

    // Fill all fields except profile picture
    await user.type(screen.getByLabelText(/First and last name/i), 'John Doe')
    await user.type(screen.getByRole('textbox', { name: /Email address/i }), 'john@example.com')
    await user.type(screen.getByLabelText(/Additional contact/i), 'johndoe')
    await user.type(screen.getByLabelText(/Job title/i), 'Engineer')
    await user.type(screen.getByLabelText(/Organization/i), 'Tech Company')
    await user.click(screen.getByRole('button', { name: /Experience/i }))
    await user.click(screen.getByRole('option', { name: '10+ years' }))
    await user.click(screen.getByRole('checkbox', { name: /privacy policy/i }))
    await user.click(screen.getByRole('checkbox', { name: /publish my profile/i }))

    // Complete the captcha
    await act(async () => {
      fireEvent.click(screen.getByTestId('turnstile'))
    })

    // Submit form
    const submitButton = screen.getByRole('button', { name: /Create my profile/i })
    await act(async () => {
      fireEvent.click(submitButton)
    })

    // Should not submit without profile picture
    expect(mockOnSubmit).not.toHaveBeenCalled()
  })

  it('renders experience dropdown with correct options', async () => {
    const user = userEvent.setup()
    render(<RegisterMentorForm isLoading={false} isError={false} onSubmit={mockOnSubmit} />)

    const select = screen.getByRole('button', { name: /Experience/i })
    await user.click(select)

    // Check options exist
    expect(screen.getByRole('option', { name: '1–5 years' })).toBeInTheDocument()
    expect(screen.getByRole('option', { name: /5-10 years/i })).toBeInTheDocument()
    expect(screen.getByRole('option', { name: /10\+ years/i })).toBeInTheDocument()
  })

  it('renders the turnstile captcha component', () => {
    render(<RegisterMentorForm isLoading={false} isError={false} onSubmit={mockOnSubmit} />)

    expect(screen.getByTestId('turnstile')).toBeInTheDocument()
  })

  it('disables submit button without a captcha token', async () => {
    render(<RegisterMentorForm isLoading={false} isError={false} onSubmit={mockOnSubmit} />)

    const submitButton = screen.getByRole('button', { name: /Create my profile/i })

    // Submit button should be disabled without a captcha token
    expect(submitButton).toBeDisabled()
  })

  it('enables submit button after captcha completion', async () => {
    render(<RegisterMentorForm isLoading={false} isError={false} onSubmit={mockOnSubmit} />)

    const submitButton = screen.getByRole('button', { name: /Create my profile/i })

    // Initially disabled
    expect(submitButton).toBeDisabled()

    // Complete the captcha
    await act(async () => {
      fireEvent.click(screen.getByTestId('turnstile'))
    })

    await waitFor(() => {
      // Should be enabled after the captcha
      expect(submitButton).not.toBeDisabled()
    })
  })

  it('displays preview for selected profile picture', async () => {
    render(<RegisterMentorForm isLoading={false} isError={false} onSubmit={mockOnSubmit} />)

    const file = new File(['fake-image'], 'profile.jpg', { type: 'image/jpeg' })
    const fileInput = screen.getByLabelText(/Mentor photo/i) as HTMLInputElement

    // Mock FileReader
    const mockFileReader = {
      readAsDataURL: jest.fn(),
      onloadend: null as (() => void) | null,
      result: 'data:image/jpeg;base64,fake-image-data',
    }

    jest
      .spyOn(global, 'FileReader')
      .mockImplementation(() => mockFileReader as unknown as FileReader)

    await act(async () => {
      fireEvent.change(fileInput, { target: { files: [file] } })
    })

    // Trigger onloadend
    await act(async () => {
      if (mockFileReader.onloadend) {
        mockFileReader.onloadend()
      }
    })

    await waitFor(() => {
      expect(screen.getByText(/Photo selected:/i)).toBeInTheDocument()
    })

    jest.restoreAllMocks()
  })

  it('validates invalid email format', async () => {
    const user = userEvent.setup()
    render(<RegisterMentorForm isLoading={false} isError={false} onSubmit={mockOnSubmit} />)

    await user.type(screen.getByRole('textbox', { name: /Email address/i }), 'invalid-email')

    await act(async () => {
      fireEvent.click(screen.getByTestId('turnstile'))
    })

    const submitButton = screen.getByRole('button', { name: /Create my profile/i })
    await act(async () => {
      fireEvent.click(submitButton)
    })

    // Form should not be submitted with invalid email
    await waitFor(() => {
      expect(mockOnSubmit).not.toHaveBeenCalled()
    })
  })

  it('allows canceling selected image', async () => {
    render(<RegisterMentorForm isLoading={false} isError={false} onSubmit={mockOnSubmit} />)

    const file = new File(['fake-image'], 'profile.jpg', { type: 'image/jpeg' })
    const fileInput = screen.getByLabelText(/Mentor photo/i) as HTMLInputElement

    const mockFileReader = {
      readAsDataURL: jest.fn(),
      onloadend: null as (() => void) | null,
      result: 'data:image/jpeg;base64,fake-image-data',
    }

    jest
      .spyOn(global, 'FileReader')
      .mockImplementation(() => mockFileReader as unknown as FileReader)

    await act(async () => {
      fireEvent.change(fileInput, { target: { files: [file] } })
    })

    await act(async () => {
      if (mockFileReader.onloadend) {
        mockFileReader.onloadend()
      }
    })

    await waitFor(() => {
      expect(screen.getByText(/Photo selected:/i)).toBeInTheDocument()
    })

    // Cancel the image
    const cancelButton = screen.getByRole('button', { name: /Cancel/i })
    await act(async () => {
      fireEvent.click(cancelButton)
    })

    await waitFor(() => {
      expect(screen.queryByText(/Photo selected:/i)).not.toBeInTheDocument()
    })

    jest.restoreAllMocks()
  })
})