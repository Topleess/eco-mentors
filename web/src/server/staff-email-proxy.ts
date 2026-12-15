import type { NextApiRequest, NextApiResponse } from 'next'
import { getGoApiClient, HttpError } from '@/lib/go-api-client'

const staffID = /^[a-f0-9]{8}(?:-[a-f0-9]{4}){3}-[a-f0-9]{12}$/i
const codes = new Set([
  'invalid_origin', 'invalid_input', 'recent_login_required', 'unauthorized', 'forbidden',
  'admin_handoff_required', 'email_change_rate_limited', 'email_unavailable', 'invalid_code',
  'not_found', 'email_change_unavailable', 'delivery_unavailable',
])
const statuses = new Set([400, 401, 403, 404, 409, 413, 415, 429, 503])

export function staffEmailProxy(confirm: boolean) {
  return async (req: NextApiRequest, res: NextApiResponse): Promise<void> => {
    res.setHeader('Cache-Control', 'no-store')
    if (req.method !== 'POST') {
      res.setHeader('Allow', 'POST')
      res.status(405).json({ code: 'method_not_allowed' })
      return
    }
    const origin = req.headers.origin
    if (!origin || req.headers['sec-fetch-site'] === 'cross-site') {
      res.status(403).json({ code: 'invalid_origin' })
      return
    }
    if (req.headers['content-type']?.split(';', 1)[0].trim().toLowerCase() !== 'application/json') {
      res.status(415).json({ code: 'invalid_input' })
      return
    }
    const cookie = req.cookies.admin_session
    if (!cookie) {
      res.status(401).json({ code: 'unauthorized' })
      return
    }
    const id = req.query.id
    if (!confirm && (typeof id !== 'string' || !staffID.test(id))) {
      res.status(400).json({ code: 'invalid_input' })
      return
    }
    const path = confirm ? 'email-change/confirm' : `${id}/email-change`
    try {
      // The Go API compares the browser's Origin to its configured public origin.
      const { headers } = await getGoApiClient().requestWithCookies<unknown>('POST', `/api/v1/admin/staff/${path}`, {
        cookies: `admin_session=${encodeURIComponent(cookie)}`,
        headers: { Origin: origin },
        body: req.body as Record<string, unknown>,
      })
      const setCookies = confirm ? headers.getSetCookie() : []
      if (setCookies.length) res.setHeader('Set-Cookie', setCookies)
      res.status(confirm ? 200 : 202).json({ ok: true })
    } catch (error) {
      if (error instanceof HttpError && statuses.has(error.statusCode)) {
        let code: unknown
        try { code = JSON.parse(error.body).code } catch { /* Never relay an upstream response body. */ }
        res.status(error.statusCode).json({ code: typeof code === 'string' && codes.has(code) ? code : 'email_change_unavailable' })
        return
      }
      res.status(503).json({ code: 'email_change_unavailable' })
    }
  }
}