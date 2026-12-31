import { createServer } from 'node:http'
import { once } from 'node:events'
import { readFile } from 'node:fs/promises'
import { extname } from 'node:path'

const types = {
  '.html': 'text/html; charset=utf-8',
  '.js': 'text/javascript',
  '.css': 'text/css',
  '.svg': 'image/svg+xml',
  '.gz': 'application/gzip',
}
const site = new URL('../dist-pages/', import.meta.url)
export async function servePages() {
  const server = createServer(async (req, res) => {
    try {
      const path = new URL(req.url, 'http://localhost').pathname
      if (!/^\/nodehub\/(?:assets\/)?[a-zA-Z0-9_.-]*$/.test(path) || req.method !== 'GET') throw new Error()
      const file = path.slice(9) || 'index.html'
      const content = await readFile(new URL(file, site))
      res.writeHead(200, { 'content-type': types[extname(file)] || 'text/plain' })
      res.end(content)
    } catch {
      res.writeHead(404).end()
    }
  }).listen(0, '127.0.0.1')
  await once(server, 'listening')
  const url = 'http://127.0.0.1:' + server.address().port + '/nodehub/'
  return { server, url }
}
