/** @jest-environment node */
import { readFileSync } from 'fs'
import { resolve } from 'path'

const read = (path: string): string => readFileSync(resolve(process.cwd(), path), 'utf8')

test('active interface and illustrations use the new teal family', () => {
  const files = [
    'tailwind.config.js', 'src/styles/brand-tokens.css', 'src/styles/design-tokens.css',
    'src/styles/globals.css', 'src/lib/mentor-pastel.ts',
    'src/components/mentors/HomeMentorIllustrations.tsx',
    'src/components/forms/ProfileForm.tsx', 'src/components/forms/RegisterMentorForm.tsx',
    'src/features/analytics/AnalyticsDashboard.tsx', 'src/features/analytics/RequestProgressFunnel.tsx',
  ]
  for (const file of files) {
    expect(read(file)).not.toMatch(/#(?:70e852|246b20|c9ffbf|b4f5a7|e5ffdf|d9f5d3|c6e9bf|ecf8e8|192b17)|rgb\(36 107 32/i)
  }
  expect(read('src/components/mentors/HomeMentorIllustrations.tsx')).toContain('#17A589')
  expect(read('src/styles/brand-tokens.css')).toEqual(read('../brand/colors/tokens.css'))
})
