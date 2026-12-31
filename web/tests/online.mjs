// Real, separate converter and panel origins. All input and credentials are
// fictional and the clipboard stub never writes to the system clipboard.
import { strict as assert } from 'node:assert'
import { spawn, execFileSync } from 'node:child_process'
import { once } from 'node:events'
import { mkdtemp, readFile, rm, writeFile } from 'node:fs/promises'
import { randomUUID } from 'node:crypto'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { fileURLToPath } from 'node:url'
import { launchBrowser } from './launch.mjs'
import { servePages } from './serve-pages.mjs'

const dir = await mkdtemp(join(tmpdir(), 'nodehub-online-'))
const bin = process.env.NODEHUB_BIN || fileURLToPath(new URL('../../bin/nodehub', import.meta.url))
const service = spawn(bin, ['-data', dir, '-addr', '127.0.0.1:0', '-setup-key'], {
  env: { HOME: dir, PATH: process.env.PATH },
})
let browser,
  server,
  url = process.env.NODEHUB_PAGES_URL
const password = randomUUID()
const shots = process.env.NODEHUB_SHOTS
const errors = [],
  requests = [],
  operations = []
const button = (page, name) => page.getByRole('button', { name, exact: true })
const click = (page, name) => button(page, name).click()
const shot = async (page, name) => {
  if (!shots) return
  await page.mouse.move(0, 0)
  await page.evaluate(() => {
    document.activeElement?.blur()
    window.scrollTo(0, 0)
  })
  await page.screenshot({ path: join(shots, name + '.png'), fullPage: true, animations: 'disabled' })
}
async function resize(page, width, height) {
  await page.setViewportSize({ width, height })
  await page.waitForTimeout(80)
  assert(
    await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth),
    'horizontal overflow at ' + width,
  )
}
try {
  const [started] = await once(service.stderr, 'data')
  const origin = started.toString().match(/http:\/\/127\.0\.0\.1:\d+/)?.[0]
  assert(origin, 'panel unavailable')
  if (!url) ({ server, url } = await servePages())
  const key = (await readFile(join(dir, 'setup.key'), 'utf8')).trim()
  browser = await launchBrowser()
  const context = await browser.newContext({ locale: 'zh-CN', viewport: { width: 1280, height: 800 } })
  context.setDefaultTimeout(9000)
  context.on('page', (tab) => tab.on('pageerror', (err) => errors.push(err.message)))
  context.on('request', (r) => {
    if (!/^https?:/.test(r.url())) return
    const u = new URL(r.url())
    requests.push([r.method(), r.url()])
    if (u.pathname.startsWith('/api/convert/'))
      operations.push([u.origin, u.pathname, r.headers()['x-nodehub']])
  })
  await context.addInitScript(() =>
    Object.defineProperty(navigator, 'clipboard', {
      configurable: true,
      value: {
        writeText: async (value) => {
          window.__copied = value
        },
      },
    }),
  )
  const init = await context.request.post(origin + '/api/setup', {
    headers: { 'X-NodeHub': '1', Origin: origin },
    data: { username: 'admin', password, key },
  })
  assert(init.ok())
  await context.clearCookies()
  const page = await context.newPage()
  await page.goto(url + '#subscribe', { waitUntil: 'networkidle', timeout: 45000 })
  const address = page.getByLabel('面板地址')
  const input = page.getByLabel('节点链接或配置')
  const send = button(page, '生成订阅链接')
  await address.waitFor({ timeout: 45000 })
  assert(await send.isDisabled())
  assert.equal(await button(page, '订阅链接').getAttribute('aria-pressed'), 'true')
  await shot(page, 'online-empty')
  const uuid = '12345678-1234-4234-9234-000000000345'
  const node =
    'vless://' +
    uuid +
    '@router.example.invalid:1443?encryption=none&security=tls&sni=cdn.example.invalid&type=tcp#Router'
  const filtered = 'trojan://excluded-secret@excluded.example.invalid:443#Other'
  await input.fill(node)
  await page.getByText('有效 1', { exact: true }).waitFor()
  assert(!(await page.locator('pre').innerText()).includes(uuid))
  await shot(page, 'online')
  await send.click()
  await page.getByRole('alert').filter({ hasText: '请填写自己的' }).waitFor()
  for (const invalid of [
    'http://panel.example.org:8080',
    'https://name:pass@panel.example.org/',
    'https://panel.example.org/s/private',
    'https://panel.example.org?token=private',
    'https://panel.example.org:0',
    'javascript:alert(1)',
    'vless://invalid',
  ]) {
    await address.fill(invalid)
    await send.click()
    await page.getByRole('alert').waitFor()
    assert.equal(await page.locator('dialog[open]').count(), 0)
  }
  assert(!requests.some(([, path]) => path.startsWith(origin)))
  await address.fill(origin + '/#convert')
  await send.click()
  const confirm = page.getByRole('dialog', { name: '确认接收面板' })
  await confirm.waitFor()
  assert((await confirm.innerText()).includes(origin))
  assert(!(await confirm.innerText()).includes(uuid))
  await click(confirm, '取消')
  assert.equal(context.pages().length, 1)
  await page.evaluate(() => {
    window.__open = window.open
    window.open = () => null
  })
  await send.click()
  await click(confirm, '打开面板并发送')
  await page.getByRole('alert').filter({ hasText: '拦截' }).waitFor()
  await page.evaluate(() => {
    window.open = window.__open
  })
  assert(!requests.some(([, path]) => path.startsWith(origin)))
  await input.fill(node + '\n' + filtered + '\n' + node + '\nvless://bad@broken.example.invalid:443#Bad')
  await page.getByRole('button', { name: /高级设置/ }).click()
  await page.getByLabel('节点协议').selectOption('vless')
  await page.getByText('筛除 1', { exact: true }).waitFor()
  await page.getByText('去重 1', { exact: true }).waitFor()
  assert(await send.isDisabled())
  await page.getByLabel(/跳过 1 条错误/).check()
  await click(page, '复制节点链接')
  await page.waitForFunction(() => window.__copied)
  const selected = await page.evaluate(() => window.__copied)
  assert(selected.includes(uuid) && !selected.includes('excluded') && !selected.includes('\n'))
  assert.deepEqual(operations, [])
  console.log(
    '✓ README entry, origin checks, consent, filtered share links, no panel access before confirmation',
  )
  async function openPanel() {
    await send.click()
    const [panel] = await Promise.all([context.waitForEvent('page'), click(confirm, '打开面板并发送')])
    await panel.waitForURL(origin + '/#convert')
    assert(await panel.evaluate(() => window.opener === null))
    return panel
  }
  let panel = await openPanel()
  await page.getByText(/请在新页面登录管理员账号/).waitFor()
  await click(panel, '取消接收')
  await page.getByRole('alert').filter({ hasText: '未接收节点' }).waitFor()
  assert.deepEqual(operations, [])
  await panel.close()
  panel = await openPanel()
  await page.getByText(/请在新页面登录管理员账号/).waitFor()
  await page.getByLabel('目标客户端').selectOption('verge')
  await button(panel, '取消接收').waitFor({ state: 'hidden' })
  assert.deepEqual(operations, [])
  await panel.close()
  await page.getByLabel('目标客户端').selectOption('mihomo')
  await page.getByText('筛除 1', { exact: true }).waitFor()
  await page.getByLabel(/跳过 1 条错误/).check()
  panel = await openPanel()
  await page.getByText(/请在新页面登录管理员账号/).waitFor()
  await click(page, '取消连接')
  await button(panel, '取消接收').waitFor({ state: 'hidden' })
  assert.deepEqual(operations, [])
  await panel.close()
  panel = await openPanel()
  await page.getByText(/请在新页面登录管理员账号/).waitFor()
  assert.deepEqual(operations, [])
  await panel.getByPlaceholder('输入密码').fill(password)
  await click(panel, '登录控制台')
  await page.getByText(/已发送到面板/).waitFor()
  const editor = panel.getByLabel('订阅地址或节点链接')
  assert.equal(await editor.inputValue(), selected)
  assert.equal(await button(panel, '订阅链接').getAttribute('aria-pressed'), 'true')
  assert.equal(await panel.getByLabel('目标客户端').inputValue(), 'mihomo')
  assert.deepEqual(operations, [], 'receiving a draft must not submit it')
  await click(panel, '设置名称和有效期')
  await panel.getByLabel('设备名称').fill('Router test')
  await panel.getByLabel('链接有效期').selectOption('7')
  await click(panel, '生成订阅链接')
  const dialog = panel.getByRole('dialog', { name: '订阅链接已生成' })
  const issued = await dialog.locator('textarea[readonly]').inputValue()
  assert(issued.startsWith(origin + '/s/'))
  const deepLink = new URL(
    await dialog.getByRole('link', { name: '导入 Clash Verge Rev' }).getAttribute('href'),
  )
  assert.equal(deepLink.protocol, 'clash-verge:')
  assert.equal(deepLink.host, 'install-config')
  assert.equal(deepLink.searchParams.get('url'), issued)
  const qr = dialog.getByAltText('订阅链接二维码')
  assert.equal(await qr.count(), 0)
  await click(dialog, '显示二维码')
  await qr.waitFor()
  await qr.evaluate((el) => el.decode())
  assert((await qr.getAttribute('src')).startsWith('data:image/svg+xml'))
  assert(await qr.evaluate((el) => el.naturalWidth > 0))
  if (process.env.NODEHUB_QR_CHECK) {
    const file = join(dir, 'qr.png')
    await qr.screenshot({ path: file, animations: 'disabled' })
    assert(
      execFileSync(process.env.NODEHUB_QR_CHECK, [file], { encoding: 'utf8' }).trim() === issued,
      'decoded QR mismatch',
    )
  }
  await click(dialog, '收起二维码')
  assert.equal(await qr.count(), 0)
  await click(dialog, '复制链接')
  assert.equal(await panel.evaluate(() => window.__copied), issued)
  assert.deepEqual(operations, [
    [origin, '/api/convert/preview', '1'],
    [origin, '/api/convert/issue', '1'],
  ])
  const response = await fetch(issued)
  assert.equal(response.status, 200)
  const yaml = await response.text()
  assert(
    yaml.includes(uuid) &&
      yaml.includes('proxy-groups:') &&
      !yaml.includes('excluded') &&
      !yaml.includes('broken'),
  )
  assert.equal((yaml.match(/server: /g) || []).length, 1)
  for (const core of [process.env.MIHOMO_BIN, process.env.VERGE_MIHOMO_BIN].filter(Boolean)) {
    const file = join(dir, 'router.yaml')
    await writeFile(file, yaml)
    execFileSync(core, ['-d', dir, '-t', '-f', file], { cwd: dir, stdio: 'pipe' })
  }
  const state = await (await context.request.get(origin + '/api/state')).json()
  assert.equal(state.nodes.length, 1)
  assert.equal(state.devices.length, 1)
  assert(state.devices[0].expires > Date.now() / 1000 + 6 * 86400)
  assert(
    !requests.some(
      ([, path]) => path.includes(uuid) || path.includes('excluded-secret') || path.includes(issued),
    ),
  )
  assert(!JSON.stringify(await context.storageState()).includes(uuid))
  for (const p of [page, panel]) {
    const persisted = await p.evaluate(() => JSON.stringify([localStorage, sessionStorage, location.href]))
    for (const value of [uuid, issued, 'excluded-secret']) assert(!persisted.includes(value))
  }
  assert(!(await page.locator('body').innerText()).includes(issued))
  await click(dialog, '完成')
  await click(panel, '用户与访问')
  const row = panel.locator('.device-row').filter({ hasText: 'Router test' })
  await click(row, '撤销')
  await click(panel, '撤销链接')
  await row.getByText('已撤销', { exact: true }).waitFor()
  assert.equal((await fetch(issued)).status, 404)
  await panel.close()
  console.log(
    '✓ Cancel, admin login, explicit issue, expiry, authenticated same-origin requests, anonymous YAML download and revocation',
  )
  await click(page, '清空')
  await input.fill(node)
  await page.getByLabel('目标客户端').selectOption('verge')
  await page.getByLabel('转换模板').selectOption('backup')
  await page.getByText('有效 1', { exact: true }).waitFor()
  await address.fill(origin)
  for (const width of [1024, 820, 760, 590, 390, 320]) await resize(page, width, width === 320 ? 640 : 844)
  await resize(page, 390, 844)
  const primary = await send.boundingBox()
  assert(primary.y + primary.height <= 844, 'primary action below first screen')
  await shot(page, 'online-mobile')
  panel = await openPanel()
  await page.getByText(/已发送到面板/).waitFor()
  await panel.getByLabel('订阅地址或节点链接').waitFor()
  assert.equal(await panel.getByLabel('目标客户端').inputValue(), 'verge')
  assert.equal(await panel.getByLabel('转换模板').inputValue(), 'backup')
  await click(panel, '生成订阅链接')
  const second = await panel.locator('dialog[open] textarea[readonly]').inputValue()
  assert((await (await fetch(second)).text()).includes('fallback'))
  await resize(panel, 320, 640)
  await click(panel, '显示二维码')
  assert(await panel.locator('dialog[open]').evaluate((d) => d.scrollWidth <= d.clientWidth + 1))
  assert.equal((await fetch(issued)).status, 404)
  await panel.close()
  await page.getByLabel('转换模板').selectOption('provider')
  await page.getByText('有效 1', { exact: true }).waitFor()
  panel = await openPanel()
  await page.getByText(/已发送到面板/).waitFor()
  await panel.getByLabel('订阅地址或节点链接').waitFor()
  assert.equal(await panel.getByLabel('转换模板').inputValue(), 'provider')
  await click(panel, '生成订阅链接')
  const provider = await panel.locator('dialog[open] textarea[readonly]').inputValue()
  assert.equal(await panel.getByRole('link', { name: '导入 Clash Verge Rev' }).count(), 0)
  const providerText = await (await fetch(provider)).text()
  assert(providerText.includes('proxies:') && !providerText.includes('proxy-groups:'))
  await panel.close()
  await click(page, '配置文件')
  assert.equal(await input.inputValue(), node)
  await button(page, '下载配置').waitFor()
  assert.deepEqual(errors, [])
  console.log(
    '✓ Signed-in mobile transfer, Clash Verge Rev fallback template, provider, QR code, import link and return to offline mode',
  )
} finally {
  await browser?.close()
  server?.close()
  if (service.pid && service.exitCode === null) {
    const exit = once(service, 'exit')
    service.kill('SIGTERM')
    await exit
  }
  await rm(dir, { recursive: true, force: true })
}
