// Fetch only the bundled engine before enabling input. The conversion core
// receives plain strings and never resolves hostnames or makes requests.
import './runtime/wasm_exec.js'
import binary from './runtime/nodehub.wasm.gz?url'

async function boot() {
  const go = new globalThis.Go()
  const file = await fetch(binary, { credentials: 'omit', redirect: 'error' })
  if (!file.ok || !file.body) throw new Error()
  const bytes = await new Response(file.body.pipeThrough(new DecompressionStream('gzip'))).arrayBuffer()
  const { instance } = await WebAssembly.instantiate(bytes, go.importObject)
  void go.run(instance).then(fail, fail)
  const policies = JSON.parse(globalThis.nodeHubPolicies)
  self.onmessage = ({ data }) => {
    try {
      const report = globalThis.convertNodeHub(JSON.stringify(data.input), data.preview)
      self.postMessage(JSON.parse(report))
    } catch {
      fail()
    }
  }
  self.postMessage({ policies })
}
function fail() {
  self.postMessage({ failed: true })
}
void boot().catch(fail)
