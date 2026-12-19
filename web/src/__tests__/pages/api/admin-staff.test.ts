import { createMocks } from 'node-mocks-http'
import type { NextApiRequest, NextApiResponse } from 'next'
import handler from '@/pages/api/admin/staff/[id]'
import { HttpError } from '@/lib/go-api-client'

const mockRequestWithCookies = jest.fn()
jest.mock('@/lib/go-api-client', () => ({
  HttpError: class extends Error {
    constructor(public statusCode: number, public statusText: string, public body: string) { super(statusText) }
  },
  getGoApiClient: () => ({ requestWithCookies: mockRequestWithCookies }),
}))
jest.mock('@/lib/logger', () => ({ logHttpRequest: jest.fn(), logError: jest.fn() }))

const id = 'abcde123-2e8c-4fc2-9169-4d53dd832478'
const cookie = 'admin_session=synthetic-test-session'

beforeEach(() => mockRequestWithCookies.mockReset())

it.each(['DELETE', 'PUT'] as const)('requires a session before validating a %s identifier', async (method) => {
  const { req, res } = createMocks<NextApiRequest, NextApiResponse>({ method, query: { id: 'invalid' } })
  await handler(req, res)
  expect(res.statusCode).toBe(401)
  expect(res.getHeader('Cache-Control')).toBe('no-store')
  expect(mockRequestWithCookies).not.toHaveBeenCalled()
})

it('forwards a confirmed DELETE with the session and preserves upstream authorization', async () => {
  mockRequestWithCookies.mockRejectedValueOnce(new HttpError(403, 'Forbidden', '{"error":"Forbidden"}'))
  const { req, res } = createMocks<NextApiRequest, NextApiResponse>({ method: 'DELETE', query: { id }, headers: { cookie } })
  await handler(req, res)
  expect(mockRequestWithCookies).toHaveBeenCalledWith('DELETE', `/api/v1/admin/staff/${id}`, expect.objectContaining({ cookies: cookie }))
  expect(res.statusCode).toBe(403)
  expect(res.getHeader('Cache-Control')).toBe('no-store')
})

it('rejects an ambiguous identifier instead of forwarding it', async () => {
  const { req, res } = createMocks<NextApiRequest, NextApiResponse>({ method: 'DELETE', query: { id: [id, id] }, headers: { cookie } })
  await handler(req, res)
  expect(res.statusCode).toBe(400)
  expect(mockRequestWithCookies).not.toHaveBeenCalled()
})

it.each([
  { code: 'email_change_disabled', body: { email: 'NEW@example.invalid' } },
  { code: 'admin_handoff_required', body: { role: 'moderator', active: true } },
])('forwards the upstream $code conflict', async ({ code, body }) => {
  mockRequestWithCookies.mockRejectedValueOnce(new HttpError(409, 'Conflict', JSON.stringify({ code })))
  const { req, res } = createMocks<NextApiRequest, NextApiResponse>({ method: 'PUT', query: { id }, headers: { cookie }, body })
  await handler(req, res)
  expect(mockRequestWithCookies).toHaveBeenCalledWith('PUT', `/api/v1/admin/staff/${id}`, { cookies: cookie, body })
  expect(res.statusCode).toBe(409)
  expect(res._getJSONData()).toEqual({ code })
})
