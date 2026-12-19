import { readFileSync } from 'fs'
import { join } from 'path'

test('web manifest identifies the project and does not use the old logo', () => {
  const manifest = JSON.parse(readFileSync(join(process.cwd(), 'public/site.webmanifest'), 'utf8'))
  expect(manifest.name).toBe('eco-mentors')
  expect(JSON.stringify(manifest.icons)).not.toContain('/brand/logo/')
})
