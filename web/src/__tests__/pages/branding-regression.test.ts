/** @jest-environment node */
import { readFileSync } from 'fs'
import { resolve } from 'path'

const source = (path: string) => readFileSync(resolve(process.cwd(), path), 'utf8')

test('site structured data uses eco-mentors without a legacy logo', () => {
  const app = source('src/pages/_app.tsx')
  expect(app).toContain("name: 'eco-mentors'")
  expect(app).not.toContain('brand/logo/png/icon-app/icon-app-512.png')
})

test('mentor social image uses the eco-mentors wordmark, not a legacy logo', () => {
  const og = source('src/pages/api/og/mentor.tsx')
  expect(og).toContain('eco-mentors')
  expect(og).not.toContain('public/brand/logo/svg/logomark.svg')
})
