import { createMocks, type RequestMethod } from 'node-mocks-http'
import type { NextApiRequest, NextApiResponse } from 'next'

jest.mock('@/lib/logger', () => ({
  __esModule: true,
  default: { info: jest.fn(), warn: jest.fn(), error: jest.fn() },
  info: jest.fn(),
  warn: jest.fn(),
  error: jest.fn(),
  logError: jest.fn(),
  logHttpRequest: jest.fn(),
}))

// satori + resvg are the cost this endpoint is being bounded against; the tests
// count invocations rather than paying it.
const mockImageResponse = jest.fn()
jest.mock('next/og', () => ({
  ImageResponse: jest.fn().mockImplementation((...args: unknown[]) => {
    mockImageResponse(...args)
    return { arrayBuffer: async () => new Uint8Array([0x89, 0x50, 0x4e, 0x47]).buffer }
  }),
}))

import handler from '@/pages/api/og/mentor'

// jsdom has AbortSignal but not the static timeout(), which both upstream
// fetches use. Without this every request throws and lands on the banner, so
// the happy-path assertions below would pass for the wrong reason.
if (typeof AbortSignal.timeout !== 'function') {
  AbortSignal.timeout = ((ms: number) => {
    const controller = new AbortController()
    setTimeout(() => controller.abort(), ms).unref?.()
    return controller.signal
  }) as typeof AbortSignal.timeout
}

const MENTOR = {
  mentorId: '550e8400-e29b-41d4-a716-446655440001',
  name: 'Ada Lovelace',
  job: 'Staff Engineer',
  workplace: 'Tech Corp',
  experience: '10+',
  price: 'Free',
  slug: 'ada-lovelace-1',
  updatedAt: '2026-07-08T11:22:33.444Z',
}

const mockFetch = jest.fn()

/** Upstream mentor lookup + photo fetch, both of which C8 gates behind bounds. */
function stubUpstream(): void {
  mockFetch.mockImplementation(async (url: string) => {
    if (String(url).includes('/internal/mentors')) {
      return { ok: true, json: async () => MENTOR, headers: new Map() }
    }
    // No photo in storage -> the initials fallback, no image bytes to fake.
    return { ok: false, headers: { get: () => null } }
  })
}

async function call(
  query: Record<string, string | string[]>,
  method: RequestMethod = 'GET',
): Promise<ReturnType<typeof createMocks>['res']> {
  const { req, res } = createMocks({ method, url: '/api/og/mentor', query })
  await handler(req as unknown as NextApiRequest, res as unknown as NextApiResponse)
  return res
}

beforeEach(() => {
  mockImageResponse.mockClear()
  mockFetch.mockReset()
  stubUpstream()
  global.fetch = mockFetch as unknown as typeof global.fetch
})

describe('api/og/mentor identity', () => {
  it('renders the client brand and Inter instead of the upstream wordmark', async () => {
    const res = await call({ slug: 'ada-lovelace-1' })
    expect(res.statusCode).toBe(200)
    const [tree, options] = mockImageResponse.mock.calls[0]
    const content = JSON.stringify(tree)
    expect(content).toContain('eco-mentors')
    expect(content).not.toContain('Лаборатория')
    expect(content).not.toContain('ЭкоКарьеры')
    expect(content).not.toContain('OPENMENTOR')
    expect(options.fonts.map((font: { name: string }) => font.name)).toEqual(['Inter'])
  })
})

describe('api/og/mentor bounds', () => {
  it.each<RequestMethod>(['POST', 'PUT', 'DELETE', 'PATCH'])(
    'refuses %s without doing any work',
    async (method) => {
      const res = await call({ slug: 'ada-lovelace-1' }, method)

      expect(res.statusCode).toBe(405)
      expect(res._getHeaders()['allow']).toBe('GET, HEAD')
      expect(mockFetch).not.toHaveBeenCalled()
      expect(mockImageResponse).not.toHaveBeenCalled()
    },
  )

  it.each([
    ['a missing slug', {}],
    ['an empty slug', { slug: '' }],
    ['a traversal attempt', { slug: '../../../etc/passwd' }],
    ['a path segment', { slug: 'ada/lovelace' }],
    ['uppercase', { slug: 'Ada-Lovelace-1' }],
    ['a query smuggled into the slug', { slug: 'ada?x=1' }],
    ['a repeated slug param', { slug: ['ada-lovelace-1', 'other-1'] }],
    ['65 characters', { slug: 'a'.repeat(65) }],
  ])('sheds %s to the banner before any upstream call', async (_label, query) => {
    const res = await call(query as Record<string, string | string[]>)

    expect(res.statusCode).toBe(302)
    expect(res._getRedirectUrl()).toBe('/images/banner.png')
    // A transient/refused card must not be cached as this mentor's image.
    expect(res._getHeaders()['cache-control']).toBe('no-store')
    expect(mockFetch).not.toHaveBeenCalled()
    expect(mockImageResponse).not.toHaveBeenCalled()
  })

  // A leading-hyphen slug exists in production: it predates the D29 username
  // grammar, so the bound is charset+length, not the grammar.
  it.each(['ada-lovelace-1', '-mariia-sergeeva-483', 'abc', 'a'.repeat(64)])(
    'accepts the live-shaped slug %p',
    async (slug) => {
      const res = await call({ slug })

      expect(res.statusCode).toBe(200)
      expect(res._getHeaders()['content-type']).toBe('image/png')
    },
  )

  it.each([
    ['not a number', 'abcdef'],
    ['too long', '1'.repeat(13)],
    ['repeated', ['1', '2']],
  ])('refuses a %s cache-buster before any upstream call', async (_label, v) => {
    const res = await call({ slug: 'ada-lovelace-1', v } as Record<string, string | string[]>)

    expect(res.statusCode).toBe(302)
    expect(mockFetch).not.toHaveBeenCalled()
  })

  it('accepts the cache-buster the mentor page actually sends', async () => {
    const res = await call({ slug: 'ada-lovelace-1', v: '1783946553' })

    expect(res.statusCode).toBe(200)
  })
})

describe('api/og/mentor caching', () => {
  it('renders a fresh card when the photo changes without a profile revision', async () => {
    mockFetch.mockImplementation(async (url: string) => String(url).includes('/internal/mentors')
      ? { ok: true, json: async () => MENTOR, headers: new Map() }
      : { ok: true, headers: { get: () => 'image/png' }, arrayBuffer: async () => new Uint8Array([4, 5, 6]).buffer })
    await call({ slug: 'ada-lovelace-1' })
    mockFetch.mockImplementation(async (url: string) => String(url).includes('/internal/mentors')
      ? { ok: true, json: async () => MENTOR, headers: new Map() }
      : { ok: true, headers: { get: () => 'image/png' }, arrayBuffer: async () => new Uint8Array([1, 2, 3]).buffer })
    const second = await call({ slug: 'ada-lovelace-1' })
    expect(second.statusCode).toBe(200)
    expect(mockImageResponse).toHaveBeenCalledTimes(2)
    const tree = mockImageResponse.mock.calls[1][0]
    const photo = tree.props.children[1].props.children[1].props.children.props.src as ArrayBuffer
    expect(Array.from(new Uint8Array(photo))).toEqual([1, 2, 3])
  })


})

describe('api/og/mentor concurrency', () => {
  it('sheds to the banner past the render ceiling instead of piling up', async () => {
    // Hold the upstream fetch open so renders stay in flight.
    let release: (() => void) | undefined
    const gate = new Promise<void>((resolve) => {
      release = resolve
    })
    mockFetch.mockImplementation(async (url: string) => {
      await gate
      if (String(url).includes('/internal/mentors')) {
        return { ok: true, json: async () => MENTOR, headers: new Map() }
      }
      return { ok: false, headers: { get: () => null } }
    })

    const inFlight = [
      call({ slug: 'mentor-one-1' }),
      call({ slug: 'mentor-two-2' }),
      call({ slug: 'mentor-three-3' }),
    ]
    // Let the three reach their awaits before the fourth arrives.
    await Promise.resolve()

    const shed = await call({ slug: 'mentor-four-4' })
    expect(shed.statusCode).toBe(302)
    expect(shed._getRedirectUrl()).toBe('/images/banner.png')
    expect(shed._getHeaders()['cache-control']).toBe('no-store')

    release?.()
    for (const res of await Promise.all(inFlight)) {
      expect(res.statusCode).toBe(200)
    }
    // Only the three admitted requests rendered.
    expect(mockImageResponse).toHaveBeenCalledTimes(3)
  })

  it('releases render slots once a render fails', async () => {
    mockFetch.mockRejectedValue(new Error('upstream down'))

    for (let i = 0; i < 10; i += 1) {
      const res = await call({ slug: `mentor-number-${i}` })
      expect(res.statusCode).toBe(302)
    }

    // A leaked slot would have shed request 4 onwards at capacity forever.
    stubUpstream()
    const res = await call({ slug: 'ada-lovelace-1' })
    expect(res.statusCode).toBe(200)
  })
})

it('does not render a historical price in the social card', async () => {
  mockFetch.mockImplementation(async (url: string) => String(url).includes('/internal/mentors')
    ? { ok: true, json: async () => ({ ...MENTOR, price: '$789' }), headers: new Map() }
    : { ok: false, headers: { get: () => null } })
  const res = await call({ slug: 'ada-lovelace-1' })
  expect(res.statusCode).toBe(200)
  expect(JSON.stringify(mockImageResponse.mock.calls[0][0])).not.toContain('$789')
})

it('fetches the photo using the configured absolute Go API URL', async () => {
  process.env.NEXT_PUBLIC_GO_API_URL = 'http://go-api:8081'
  await call({ slug: 'ada-lovelace-1' })
  expect(mockFetch.mock.calls[1][0]).toBe('http://go-api:8081/api/v1/mentor-photos/550e8400-e29b-41d4-a716-446655440001')
  delete process.env.NEXT_PUBLIC_GO_API_URL
})

it('requests only public mentors for social cards', async () => {
  await call({ slug: 'ada-lovelace-1' })
  expect(JSON.parse(mockFetch.mock.calls[0][1].body)).toEqual({ only_visible: true })
})

it('redirects to the banner after a previously public mentor is hidden or unpublished', async () => {
  expect((await call({ slug: 'ada-lovelace-1' }))._getHeaders()['cache-control']).toBe('no-store')
  mockFetch.mockImplementation(async () => ({ ok: false, status: 404 }))
  const res = await call({ slug: 'ada-lovelace-1' })
  expect(res.statusCode).toBe(302)
  expect(res._getRedirectUrl()).toBe('/images/banner.png')
  expect(res._getHeaders()['cache-control']).toBe('no-store')
  expect(mockImageResponse).toHaveBeenCalledTimes(1)
})
