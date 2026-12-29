// Verify the static site at a repository subpath. The test uses fictional
// configuration and goes offline before any node input or file operation.
import { launchBrowser } from './launch.mjs'
import { checkEncodedVLESS } from './vless.mjs'
import { strict as assert } from 'node:assert'
import { createServer } from 'node:http'
import { once } from 'node:events'
import { readFile } from 'node:fs/promises'
import { extname, join } from 'node:path'

const types = {
  '.html': 'text/html; charset=utf-8',
  '.js': 'text/javascript',
  '.css': 'text/css',
  '.svg': 'image/svg+xml',
  '.gz': 'application/gzip',
}
const site = new URL('../dist-pages/', import.meta.url)
let url = process.env.NODEHUB_PAGES_URL
let server, browser
try {
  if (!url) {
    server = createServer(async (req, res) => {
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
    url = 'http://127.0.0.1:' + server.address().port + '/nodehub/'
  }
  browser = await launchBrowser()
  const context = await browser.newContext({
    locale: 'zh-CN',
    viewport: { width: 1280, height: 860 },
    acceptDownloads: true,
  })
  const page = await context.newPage()
  page.setDefaultTimeout(10000)
  const requests = [],
    errors = []
  context.on('request', (r) => {
    if (/^https?:/.test(r.url())) requests.push([r.method(), r.url()])
  })
  page.on('pageerror', (e) => errors.push(e.message))
  page.on('console', (msg) => {
    if (msg.type() === 'error') errors.push(msg.text())
  })
  await page.goto(url, { timeout: 45000, waitUntil: 'networkidle' })
  const input = page.getByLabel('节点链接或配置')
  const client = page.getByLabel('目标客户端')
  const template = page.getByLabel('转换模板')
  const button = (name) => page.getByRole('button', { name, exact: typeof name === 'string' })
  const click = (name) => button(name).click()
  const text = (value) => page.getByText(value, { exact: true }).first().waitFor()
  const screenshot = async (name) => {
    if (process.env.NODEHUB_SHOTS) {
      await page.mouse.move(0, 0)
      await page.locator('.toast').waitFor({ state: 'hidden' })
      await page.evaluate(() => {
        document.activeElement?.blur()
        window.scrollTo(0, 0)
      })
      await page.waitForTimeout(200)
      await page.screenshot({
        path: join(process.env.NODEHUB_SHOTS, name + '.png'),
        fullPage: true,
        animations: 'disabled',
      })
    }
  }
  async function checkWidth(width) {
    await page.setViewportSize({ width, height: 860 })
    await page.waitForTimeout(120)
    assert(
      await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth),
      'overflow at ' + width,
    )
  }
  async function download(name) {
    const [item] = await Promise.all([page.waitForEvent('download'), click('下载配置')])
    assert.equal(item.suggestedFilename(), 'nodehub-' + name)
    return readFile(await item.path(), 'utf8')
  }
  await input.waitFor({ timeout: 45000 }).catch(async (e) => {
    console.error(await page.locator('body').innerText(), errors, requests)
    throw e
  })
  assert.equal(await button('生成订阅链接').count(), 0)
  assert.equal(await button('节点库').count(), 0)
  assert(await button('下载配置').isDisabled())
  await screenshot('desktop')
  assert(requests.every(([method, path]) => method === 'GET' && path.startsWith(url)))
  assert(requests.some(([, path]) => path.endsWith('.gz')))
  console.log('✓ Converter loaded at a project subpath with ' + requests.length + ' same-origin GET requests')
  requests.length = 0
  // Playwright WebKit's offline switch also breaks File.text() on local files.
  // Reject all HTTP(S) requests in that engine, retaining the zero-request assertion.
  if (browser.browserType().name() === 'webkit')
    await context.route(/^https?:/, (route) => route.abort('internetdisconnected'))
  else await context.setOffline(true)
  // Auto-preview is local. Changing target or source invalidates the old result.
  await input.fill('socks5://local.example.invalid:8080#First')
  await text('有效 1')
  await page.locator('pre').filter({ hasText: 'First' }).waitFor()
  await input.fill('socks5://local.example.invalid:1080#Second')
  await client.selectOption('singbox')
  await page.locator('pre').filter({ hasText: 'Second' }).waitFor()
  assert(!(await page.locator('pre').innerText()).includes('First'))
  assert((await page.locator('pre').innerText()).includes('outbounds'))
  await click('清空')
  assert.equal(await page.locator('pre').count(), 0)
  await checkEncodedVLESS(page, input)
  await page.waitForTimeout(200)
  await screenshot('encoded-vless')
  await click('清空')
  console.log('✓ Encoded VLESS preview, validation and OpenClash YAML download offline')
  await click('试用示例')
  const sample = await input.inputValue()
  const withWarning = sample.replace('&type=tcp', '&spx=%2Fdemo&type=tcp')
  await client.selectOption('verge')
  await click('预览配置')
  await text('有效 3')
  const pre = page.locator('pre')
  assert(!(await pre.innerText()).includes('12345678-1234'))
  const yaml = await download('full.yaml')
  assert(yaml.includes('proxy-groups:') && yaml.includes('12345678-1234'))
  await page.waitForTimeout(200)
  await screenshot('preview')
  for (const mode of ['speed', 'backup']) {
    await template.selectOption(mode)
    await click('预览配置')
    await text('有效 3')
    assert((await pre.innerText()).includes(mode === 'speed' ? 'url-test' : 'fallback'))
  }
  await template.selectOption('provider')
  await click('预览配置')
  await text('有效 3')
  const provider = await download('provider.yaml')
  assert(!provider.includes('proxy-groups:') && provider.includes('proxies:'))
  await client.selectOption('singbox')
  await click('预览配置')
  await text('有效 3')
  const json = await download('singbox.json')
  assert.equal(JSON.parse(json).outbounds.length, 4)
  await input.fill(withWarning)
  await client.selectOption('links')
  const links = await download('links.txt')
  assert.equal(links.split('\n').length, 3)
  assert(links.includes('spx=%2Fdemo'))
  await page.evaluate(() =>
    Object.defineProperty(navigator, 'clipboard', {
      configurable: true,
      value: {
        writeText: async (v) => {
          window.__copy = v
        },
      },
    }),
  )
  await click('复制配置')
  await page.waitForFunction(() => window.__copy)
  assert.equal(await page.evaluate(() => window.__copy), links)
  // HTTP and privacy-restricted browsers can reject both clipboard APIs.
  await page.evaluate(() => {
    navigator.clipboard.writeText = async () => {
      throw new DOMException('Denied', 'NotAllowedError')
    }
    document.execCommand = () => {
      throw new DOMException('Denied', 'NotAllowedError')
    }
  })
  await click('复制配置')
  await page.getByText(/复制权限受限，请下载配置/).waitFor()
  assert.equal(await page.locator('textarea').count(), 1)
  assert.equal(await input.inputValue(), withWarning)
  await client.selectOption('v2ray')
  const encoded = await download('base64.txt')
  assert.equal(Buffer.from(encoded, 'base64').toString('utf8'), links)
  for (const [name, content] of [
    ['nodes.yaml', provider],
    ['input.json', json],
    ['input.txt', encoded],
  ]) {
    await click('清空')
    await page
      .locator('input[type=file]')
      .setInputFiles({ name, mimeType: 'text/plain', buffer: Buffer.from(content) })
    await click('预览配置')
    await text('有效 3')
  }
  await input.fill('https://sub.example.invalid/test-only')
  await page.getByText(/浏览器版不会读取远程地址/).waitFor()
  assert(await button('预览配置').isDisabled())
  assert(await button('复制配置').isDisabled())
  assert.equal(await button('读取并预览').count(), 0)
  await click('试用示例')
  await click('替换为示例')
  assert.equal(await input.inputValue(), sample)
  await client.selectOption('mihomo')
  await template.selectOption('select')
  await input.fill(withWarning)
  await click('下载配置')
  await text('请核对转换提示')
  await click('取消')
  await click(/高级设置/)
  await page.getByLabel('节点协议').selectOption('ss')
  await click('预览配置')
  await text('有效 1')
  await text('筛除 2')
  for (const w of [1024, 820, 760, 590, 390, 320]) await checkWidth(w)
  await click('切换主题')
  await checkWidth(390)
  await screenshot('dark-mobile')
  await click('切换主题')
  await click(/高级设置/)
  await click('清空')
  assert.equal(await input.inputValue(), '')
  await screenshot('mobile')
  // Large outputs avoid token-by-token DOM rendering. They remain complete and masked.
  const many = Array.from(
    { length: 150 },
    (_, i) => 'socks5://user:dummy-secret@node' + i + '.example.invalid:1080#Node' + i,
  ).join('\n')
  await input.fill(many)
  await text('有效 150')
  const large = await pre.innerText()
  assert(large.includes('Node149') && !large.includes('dummy-secret'))
  assert.equal(await pre.locator('.code-line').count(), 0)
  await checkWidth(320)
  await page
    .locator('input[type=file]')
    .setInputFiles({ name: 'too-large.txt', mimeType: 'text/plain', buffer: Buffer.alloc(2097153) })
  await page.getByText(/文件不能超过 2 MiB/).waitFor()
  assert.equal(await input.inputValue(), many)
  const numbered = many.split('\n')
  numbered[79] = 'vless://bad@error.example.invalid:443#Invalid'
  await input.fill(numbered.join('\n'))
  await click('预览配置')
  await click('定位输入')
  assert(
    await input.evaluate((el) => {
      const ratio = el.scrollTop / el.scrollHeight
      return (
        ratio > 0.4 && ratio < 0.65 && el.value.slice(el.selectionStart, el.selectionEnd).endsWith('#Invalid')
      )
    }),
    'the selected line must be visible in the middle of a long wrapped file',
  )
  assert.equal(await page.locator('textarea').count(), 1)
  await input.fill('invalid-file-without-nodes')
  await click('预览配置')
  await page.getByRole('alert').waitFor()
  assert(await button('下载配置').isDisabled())
  assert(await button('复制配置').isDisabled())
  await client.selectOption('verge')
  await client.selectOption('singbox')
  await input.fill('socks5://local.example.invalid:1080#Latest')
  await client.selectOption('links')
  const recent = await download('links.txt')
  assert(recent.includes('Latest') && !recent.includes('Node149'))
  await client.selectOption('mihomo')
  await input.fill('socks5://local.example.invalid:1080#Mobile')
  await click('预览配置')
  await text('有效 1')
  await page.waitForFunction(() => document.activeElement?.classList.contains('results'))
  await click('返回输入')
  await page.waitForFunction(() => document.activeElement?.classList.contains('source-card'))
  await click('清空')
  assert.deepEqual(requests, [])
  assert.deepEqual(errors, [])
  assert(!JSON.stringify(await context.storageState()).includes('example.invalid'))
  console.log(
    '✓ Five offline exports, three strategies, redaction, file import, confirmation, filters, mobile layout, zero network requests during conversion',
  )
} finally {
  await browser?.close()
  server?.close()
}
