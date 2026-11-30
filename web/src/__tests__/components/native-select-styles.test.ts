import fs from 'fs'
import path from 'path'
import postcss from 'postcss'

test('single-line field selects use the platform chevron with room for its label', () => {
  const css = fs.readFileSync(path.join(process.cwd(), 'src/styles/globals.css'), 'utf8')
  const root = postcss.parse(css)
  let rule: postcss.Rule | undefined
  root.walkRules('select.field:not([multiple]):not([size]), select.native-select:not([multiple]):not([size])', found => { if (!rule) rule = found })
  expect(rule).toBeDefined()
  const declarations = Object.fromEntries((rule?.nodes ?? []).filter(node => node.type === 'decl').map(node => [node.prop, node.value]))
  expect(declarations.appearance).toBe('none')
  expect(declarations['background-image']).toContain('M1 1l3.5 3.5L8 1')
  expect(declarations['background-repeat']).toBe('no-repeat')
  expect(declarations['padding-right']).toBe('2.5rem')
})
