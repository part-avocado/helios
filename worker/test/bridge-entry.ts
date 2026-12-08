// The bridge alone, served as a Worker, for bridge.test.ts: on Cloudflare only
// the site's container reaches it (src/index.ts).
import { bridge } from '../src/bridge.ts'

export default { fetch: (request, env) => bridge(request, env) } satisfies ExportedHandler<Env>
