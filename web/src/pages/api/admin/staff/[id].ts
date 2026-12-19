import { researchProxy } from '@/server/research-proxy'
import { withObservability } from '@/lib/with-observability'

const proxy = researchProxy('/admin/staff', ['PUT', 'DELETE'], true, true)
const staffID = /^[a-f0-9]{8}(?:-[a-f0-9]{4}){3}-[a-f0-9]{12}$/i

export const config = { api: { bodyParser: { sizeLimit: '4kb' } } }

export default withObservability('/api/admin/staff/:id', async (req, res) => {
  const { id } = req.query
  if (req.headers.cookie && (req.method === 'PUT' || req.method === 'DELETE') && (typeof id !== 'string' || !staffID.test(id))) {
    res.setHeader('Cache-Control', 'no-store')
    res.status(400).json({ error: 'Invalid identifier' })
    return
  }
  await proxy(req, res)
})
