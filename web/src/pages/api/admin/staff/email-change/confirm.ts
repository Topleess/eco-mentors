import { withObservability } from '@/lib/with-observability'
import { staffEmailProxy } from '@/server/staff-email-proxy'

export const config = { api: { bodyParser: { sizeLimit: '4kb' } } }

export default withObservability('/api/admin/staff/email-change/confirm', staffEmailProxy(true))