import { render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import OrderMentor from '@/pages/mentor/[slug]/contact'
import type { MentorBase } from '@/types'

jest.mock('@marsidev/react-turnstile', () => {
  const react = jest.requireActual('react')
  return {
    __esModule: true,
    Turnstile: react.forwardRef(function MockTurnstile(
      { onSuccess }: { onSuccess?: (token: string) => void },
      ref: React.Ref<{ reset: () => void }>
    ) {
      react.useImperativeHandle(ref, () => ({
        reset: () => setTimeout(() => onSuccess?.('fresh-turnstile-token'), 0),
      }))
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

// Chrome is stubbed, but the contact form itself is the real component: what is
// under test is whether the upstream reason survives all the way to the panel.
jest.mock('@/components', () => ({
  __esModule: true,
  ...(jest.requireActual('@/components') as Record<string, unknown>),
  NavHeader: () => <div />,
  Footer: () => <div />,
  NoIndexHead: () => null,
  Koalendar: () => <div />,
  CalendlabWidget: () => <div />,
}))

jest.mock('react-calendly', () => ({
  __esModule: true,
  InlineWidget: ({ prefill }: { prefill?: { customAnswers?: { a1?: string } } }) => (
    <div data-testid="calendly">{prefill?.customAnswers?.a1}</div>
  ),
}))

jest.mock('@/lib/analytics', () => ({
  __esModule: true,
  default: {
    event: jest.fn(),
    events: {
      MENTOR_CONTACT_PAGE_VIEWED: 'mentor_contact_page_viewed',
      MENTEE_CONTACT_SUBMITTED: 'mentee_contact_submitted',
    },
  },
}))

jest.mock('@/lib/posthog', () => ({
  __esModule: true,
  captureException: jest.fn(),
}))

const mentor: MentorBase = {
  id: 7,
  mentorId: '550e8400-e29b-41d4-a716-446655440000',
  slug: 'ivan-petrov-7',
  name: 'Ivan Petrov',
  job: 'Staff Engineer',
  workplace: 'Tech Corp',
  description: null,
  about: null,
  competencies: 'Go, PostgreSQL',
  experience: '10+',
  price: '$100',
  tags: ['Backend'],
  menteeCount: 38,
  photo_url: null,
  sortOrder: 1,
  isVisible: true,
  isNew: false,
  calendarType: 'none',
}

/** Fill the real form and send it, so the page runs its own fetch handling. */
async function submitContactForm(notes?: string): Promise<void> {
  const user = userEvent.setup()
  await user.type(screen.getByLabelText(/Email address/i), 'mentee@example.com')
  await user.type(screen.getByLabelText(/First and last name/i), 'Jane Mentee')
  await user.type(
    screen.getByLabelText(/What topic would you like to discuss/i),
    'I would like help planning a move into platform engineering.'
  )
  if (notes) await user.type(screen.getByLabelText(/If there is anything else important/i), notes)
  await user.click(screen.getByTestId('turnstile'))
  await user.click(screen.getByRole('button', { name: /Send request/i }))
}

function respondWith(status: number, body: unknown): void {
  global.fetch = jest.fn().mockResolvedValue({
    ok: status >= 200 && status < 300,
    status,
    json: async () => {
      if (body === undefined) throw new SyntaxError('Unexpected token < in JSON')
      return body
    },
  })
}

describe('Mentor contact page error surface', () => {
  beforeEach(() => {
    jest.clearAllMocks()
    window.localStorage.clear()
  })

  it('shows a read-only notice instead of a request form in demo mode', () => {
    render(<OrderMentor mentor={mentor} demoReadOnly />)

    expect(screen.getByText(/This demo is read-only/i)).toBeInTheDocument()
    expect(screen.getByText(/mentor account already contains synthetic examples/i)).toBeInTheDocument()
    expect(screen.getByRole('link', { name: /view mentor demo/i })).toHaveAttribute(
      'href',
      '/demo-login'
    )
    expect(screen.queryByLabelText(/Email address/i)).not.toBeInTheDocument()
  })

  // The route forwards the upstream 4xx body; if the page drops it, the mentee
  // is told "something went wrong" about a problem they could have fixed.
  it.each([
    [400, 'Captcha verification failed', 'Captcha verification failed.'],
    [400, 'Validation failed', 'Validation failed.'],
    [429, 'Too many requests, try again later', 'Too many requests, try again later.'],
  ])('shows the upstream %i reason to the mentee', async (status, error, expected) => {
    respondWith(status, { success: false, error })
    render(<OrderMentor mentor={mentor} demoReadOnly={false} />)

    await submitContactForm()

    await waitFor(() => expect(screen.getByRole('alert')).toHaveTextContent(expected))
    expect(screen.queryByText(/Something went wrong/i)).not.toBeInTheDocument()
    // Still retryable: the form stays mounted with a live submit button.
    expect(screen.getByRole('button', { name: /Send request/i })).toBeEnabled()
  })

  it.each([
    [500, { error: 'Internal server error' }],
    [502, { error: 'pq: password authentication failed' }],
    [504, undefined], // gateway HTML: res.json() rejects
  ])('never renders a %i body', async (status, body) => {
    respondWith(status, body)
    render(<OrderMentor mentor={mentor} demoReadOnly={false} />)

    await submitContactForm()

    await waitFor(() => expect(screen.getByRole('alert')).toBeInTheDocument())
    expect(screen.getByRole('alert')).toHaveTextContent(/Something went wrong/i)
    expect(screen.getByRole('alert')).not.toHaveTextContent(/server error|password/i)
  })

  it('still shows the success state on a 200', async () => {
    respondWith(200, { success: true, requestId: 'req-42' })
    render(<OrderMentor mentor={mentor} demoReadOnly={false} />)

    await submitContactForm()

    await waitFor(() => expect(screen.getByText(/Request sent/i)).toBeInTheDocument())
    expect(screen.getByText(/req-42/)).toBeInTheDocument()
    expect(screen.queryByRole('alert')).not.toBeInTheDocument()
    expect(JSON.parse((global.fetch as jest.Mock).mock.calls[0][1].body)).toEqual({
      name: 'Jane Mentee', email: 'mentee@example.com', intro: 'I would like help planning a move into platform engineering.',
      mentorId: mentor.mentorId, captchaToken: expect.any(String),
    })
  })

  it('sends optional notes as part of the request text without sending level or contacts', async () => {
    respondWith(200, { success: true, calendar_url: 'https://calendly.com/jane/30min' })
    render(<OrderMentor mentor={mentor} demoReadOnly={false} />)

    await submitContactForm('  I have already completed one course.  ')

    expect(await screen.findByText(/Request sent/i)).toBeInTheDocument()
    expect(screen.getByTestId('calendly').textContent).toBe('I would like help planning a move into platform engineering.')
    expect(global.fetch).toHaveBeenCalledWith('/api/contact-mentor', expect.objectContaining({ method: 'POST' }))
    expect(JSON.parse((global.fetch as jest.Mock).mock.calls[0][1].body)).toEqual({
      name: 'Jane Mentee', email: 'mentee@example.com',
      intro: 'I would like help planning a move into platform engineering.\n\nI have already completed one course.',
      mentorId: mentor.mentorId, captchaToken: expect.any(String),
    })
  })

  it('falls back to the generic message when the network call fails outright', async () => {
    global.fetch = jest.fn().mockRejectedValue(new TypeError('Failed to fetch'))
    render(<OrderMentor mentor={mentor} demoReadOnly={false} />)

    await submitContactForm()

    await waitFor(() =>
      expect(screen.getByRole('alert')).toHaveTextContent(/Something went wrong/i)
    )
  })
})

it('hides historical prices in desktop and mobile recaps', () => {
  const { container } = render(<OrderMentor mentor={mentor} demoReadOnly={false} />)
  expect(container.textContent).not.toContain('$100')
})


describe('booking links after a successful request', () => {
  beforeEach(() => { window.localStorage.clear() })

  it.each([
    'https://calendar.google.com/calendar/appointments/schedules/AcZssZ-example?gv=true',
    'https://calendly.com/jane/30min?month=2026-12',
    'https://outlook.office.com/book/Example@contoso.com/',
    'https://cal.com/jane/30min',
    'https://koalendar.com/e/meet-jane',
  ])('offers the response link %s even if the profile type is stale', async (url) => {
    respondWith(200, { success: true, requestId: 'req-42', calendar_url: url })
    render(<OrderMentor mentor={{ ...mentor, calendarType: 'none' }} demoReadOnly={false} />)
    await submitContactForm()
    expect(await screen.findByRole('link', { name: /book a session/i })).toHaveAttribute('href', url)
  })

  it.each([
    'https://attacker.example/calendly.com/jane',
    'https://calendly.com.attacker.example/jane',
    'https://notcalendly.com/jane',
  ])('never embeds a spoofed provider URL %s', async (url) => {
    respondWith(200, { success: true, calendar_url: url })
    render(<OrderMentor mentor={{ ...mentor, calendarType: 'calendly' }} demoReadOnly={false} />)
    await submitContactForm()
    expect(await screen.findByText(/Request sent/i)).toBeInTheDocument()
    expect(screen.queryByTestId('calendly')).not.toBeInTheDocument()
    expect(screen.getByRole('link', { name: /book a session/i })).toHaveAttribute('href', url)
  })

  it.each(['https://calendly.com@attacker.example/jane', 'https://user:pass@calendly.com/jane'])('rejects userinfo in booking URL %s', async (url) => {
    respondWith(200, { success: true, calendar_url: url })
    render(<OrderMentor mentor={mentor} demoReadOnly={false} />)
    await submitContactForm()
    expect(await screen.findByText(/Request sent/i)).toBeInTheDocument()
    expect(screen.queryByRole('link', { name: /book a session/i })).not.toBeInTheDocument()
  })

  it('does not render a booking link or widget for a dangerous response URL', async () => {
    respondWith(200, { success: true, calendar_url: 'javascript:alert(1)' })
    render(<OrderMentor mentor={{ ...mentor, calendarType: 'calendly' }} demoReadOnly={false} />)
    await submitContactForm()
    expect(await screen.findByText(/Request sent/i)).toBeInTheDocument()
    expect(screen.queryByRole('link', { name: /book a session/i })).not.toBeInTheDocument()
    expect(screen.queryByTestId('calendly')).not.toBeInTheDocument()
  })
})
