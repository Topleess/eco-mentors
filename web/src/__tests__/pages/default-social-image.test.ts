/** @jest-environment node */
import { createHash } from 'crypto'
import { readFileSync } from 'fs'
import { resolve } from 'path'
import seo from '@/config/seo'

const read = (path: string) => readFileSync(resolve(process.cwd(), path))

test('default social image is the eco-mentors banner at the existing URL', () => {
  const image = read('public/images/banner.png')
  expect(seo.imageUrl).toMatch(/\/images\/banner\.png$/)
  expect(image.subarray(0, 8).toString('hex')).toBe('89504e470d0a1a0a')
  expect([image.readUInt32BE(16), image.readUInt32BE(20)]).toEqual([1200, 630])
  expect(createHash('sha256').update(image).digest('hex')).not.toBe('3207dc8e0c60884035b393ddf59e9a8bcf1bf88e0694bf6d65ef6c731d3392dd')
})
