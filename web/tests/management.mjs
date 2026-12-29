// Real browser flows on a temporary, loopback-only instance, using fixtures.
import { strict as assert } from 'node:assert'
import { spawn } from 'node:child_process'
import { randomUUID } from 'node:crypto'
import { once } from 'node:events'
import { mkdtemp, readFile, rm, writeFile } from 'node:fs/promises'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { fileURLToPath } from 'node:url'
import { launchBrowser } from './launch.mjs'
const bin = process.env.NODEHUB_BIN || fileURLToPath(new URL('../../bin/nodehub', import.meta.url))
const dir = await mkdtemp(join(tmpdir(), 'nodehub-panel-'))
const server = spawn(bin, ['-data', dir, '-addr', '127.0.0.1:0'], {
  env: { PATH: process.env.PATH, HOME: dir },
})
let browser
try {
  const [log] = await once(server.stderr, 'data')
  const origin = log.toString().match(/http:\/\/127\.0\.0\.1:\d+/)?.[0]
  assert(origin)
  browser = await launchBrowser()
  const page = await browser.newPage({
    locale: 'zh-CN',
    viewport: { width: 1366, height: 768 },
    acceptDownloads: true,
  })
  const errors = []
  page.setDefaultTimeout(6000)
  page.on('pageerror', (e) => errors.push(e.message))
  const modal = page.locator('dialog.main-dialog[open]')
  const press = (name, scope = page) =>
    scope.getByRole('button', { name, exact: typeof name === 'string' }).click()
  const submit = (name) => press(name, modal)
  const state = async () => await (await page.request.get(origin + '/api/state')).json()
  async function call(op, input) {
    const response = await page.request.post(origin + '/api/' + op, {
      data: { rev: (await state()).rev, ...input },
      headers: { 'X-NodeHub': '1' },
    })
    assert.equal(response.status(), 200, op)
    return response.json()
  }
  async function layout(view, width = 320) {
    const prev = view.viewportSize()
    await view.setViewportSize({ width, height: 700 })
    await view.waitForTimeout(180)
    assert(
      await view.evaluate(
        () =>
          document.documentElement.scrollWidth <= innerWidth &&
          [...document.querySelectorAll('dialog[open]')].every((el) => el.scrollWidth <= el.clientWidth + 1),
      ),
      'horizontal overflow at ' + width,
    )
    await view.setViewportSize(prev)
  }
  async function download() {
    const pending = page.waitForEvent('download')
    await submit('下载配置')
    return readFile(await (await pending).path(), 'utf8')
  }
  await page.goto(origin)
  const password = randomUUID()
  await page.getByPlaceholder('至少 12 个字符').fill(password)
  await page.getByPlaceholder('再次输入密码').fill(password)
  await press('开始使用')
  await page.locator('.converter').waitFor()
  const nav = await page.locator('nav .nav-link').allTextContents()
  assert.deepEqual(
    nav.map((s) => s.trim()),
    [
      '工作台',
      '订阅转换',
      '节点管理',
      '订阅管理',
      '分流策略',
      '链式代理',
      '服务器',
      '探针中心',
      '用户与访问',
      '系统设置',
    ],
  )
  for (const host of ['出口', '中转', '入口']) {
    const index = ['入口', '中转', '出口'].indexOf(host)
    await call('nodes/save', {
      node: {
        name: host + '主机',
        type: 'socks5',
        server: 'node' + index + '.example.invalid',
        port: 1080,
        options: { username: 'fixture', password: 'sample-credential' },
      },
    })
  }
  await page.reload()
  await press('链式代理')
  await press('新建链路')
  await modal.getByPlaceholder('例如 家庭设备专线').fill('家庭链路')
  for (let i = 0; i < 3; i++) await modal.locator('.route-options button').first().click()
  await submit('反转顺序')
  await submit('反转顺序')
  await layout(page)
  await submit('保存链路')
  await page.locator('.route-card').waitFor()
  await layout(page, 390)
  await press('预览配置')
  const preview = modal.locator('pre.config-code')
  await preview.filter({ hasText: 'dialer-proxy' }).waitFor()
  assert(!(await preview.innerText()).includes('sample-credential'))
  const yaml = await download()
  assert(yaml.includes('sample-credential') && yaml.includes('dialer-proxy: NH · 家庭链路 · 2'))
  await modal.locator('select').first().selectOption('singbox')
  await preview.filter({ hasText: 'detour' }).waitFor()
  assert.equal(JSON.parse(await download()).outbounds.at(-1).detour, 'NH · 家庭链路 · 2')
  await layout(page)
  await submit('新建订阅')
  assert(await modal.locator('input[value="singbox"]').isChecked())
  await modal.locator('input[value="full"]').check()
  await submit('保存草稿')
  await press('预览并发布', page.locator('.sub-card'))
  await submit('确认发布')
  await modal.getByPlaceholder('如 书房电脑、家庭路由器').waitFor()
  await submit('取消')
  assert.equal((await state()).subs[0].scope, 'chains')
  console.log('✓ ordered chains, redacted preview, JSON and YAML downloads, subscription publication')
  await press('用户与访问')
  await press('新增用户')
  const userPass = randomUUID()
  await modal.getByPlaceholder('如 小林、family-01').fill('family')
  await modal.getByPlaceholder('至少 12 个字符').fill(userPass)
  await modal.getByRole('spinbutton').fill('1')
  await modal.locator('.pick-list input').check()
  await layout(page)
  await submit('保存用户')
  await page.locator('.user-row').waitFor()
  await layout(page)
  const member = await browser.newPage({ locale: 'zh-CN', viewport: { width: 390, height: 844 } })
  member.setDefaultTimeout(6000)
  member.on('pageerror', (e) => errors.push(e.message))
  await member.goto(origin)
  await member.locator('input[name=username]').fill('family')
  await member.getByPlaceholder('输入密码').fill(userPass)
  await press('登录控制台', member)
  await member.getByText('我的订阅', { exact: true }).waitFor()
  assert.equal(await member.locator('aside').count(), 0)
  await member.getByPlaceholder('如 家庭路由器').fill('手机')
  await press('生成设备链接', member)
  const linkBox = member.locator('dialog textarea[readonly]')
  let link = await linkBox.inputValue()
  assert.equal(await (await fetch(link)).text(), yaml)
  await press('完成', member)
  await layout(member)
  await member.getByText(/设备已达上限。要添加新设备/).waitFor()
  assert.equal(await member.getByRole('button', { name: '生成设备链接' }).count(), 0)
  await press('重发', member)
  await press('确认重发', member)
  await linkBox.waitFor()
  assert.equal((await fetch(link)).status, 404)
  link = await linkBox.inputValue()
  await press('完成', member)
  await press('修改密码', member)
  await member.locator('input[autocomplete=current-password]').fill(userPass)
  const updatedPass = randomUUID()
  for (const field of await member.locator('input[autocomplete=new-password]').all())
    await field.fill(updatedPass)
  await press('更新密码', member)
  await member.locator('dialog.main-dialog').waitFor({ state: 'hidden' })
  await page.reload()
  await press(/^订阅用户/)
  await press(/1 \/ 1 台/, page.locator('.user-row'))
  await page.getByText(/设备已达上限，请先撤销旧链接或调整设备上限/).waitFor()
  assert.equal(await page.getByRole('button', { name: '添加设备' }).count(), 0)
  await press('查看全部设备')
  await press('添加设备')
  assert(
    await modal
      .locator('option', { hasText: 'family' })
      .evaluate((el) => el.matches(':disabled') && el.textContent.includes('已达上限')),
  )
  await submit('取消')
  await press('撤销', member)
  await press('撤销链接', member)
  await member.getByPlaceholder('如 家庭路由器').fill('备用手机')
  assert.equal((await fetch(link)).status, 404)
  await press('生成设备链接', member)
  await linkBox.waitFor()
  link = await linkBox.inputValue()
  assert.equal((await fetch(link)).status, 200)
  await press('完成', member)
  await page.reload()
  await press(/^订阅用户/)
  await press('编辑', page.locator('.user-row'))
  await modal.getByText(/停用账号并撤销/).click()
  await submit('保存用户')
  await press('确认保存')
  await page.locator('.user-row').getByText('已停用').waitFor()
  assert.equal((await fetch(link)).status, 404)
  await press('刷新', member)
  await member.getByText('欢迎回来', { exact: true }).waitFor()
  await member.close()
  console.log('✓ member sign-in, issue, device limit, renew, password update and immediate revocation')
  await press('服务器')
  await press('登记服务器')
  await modal.getByPlaceholder('例如 个人云主机').fill('测试服务器')
  await modal.getByPlaceholder('IP 或域名，不含端口').fill('server.example.invalid')
  await submit('保存')
  await press(/探针中心/, page.locator('main'))
  await press('接入此主机')
  await modal.getByRole('checkbox').check()
  await submit('生成探针配置')
  await modal.getByLabel('探针配置', { exact: true }).waitFor()
  await layout(page)
  const compose = await download()
  assert(
    compose.includes('name: nodehub-probe') && compose.includes('/probe.json') && !compose.includes('ports:'),
  )
  await submit('Linux 程序')
  const config = JSON.parse(await download())
  assert.equal(config.url, origin)
  assert(config.allowHttp && compose.includes(config.token))
  // The release job tests this download with a fresh, temporary server.
  if (process.env.NODEHUB_PROBE_TEMPLATE) {
    const template = compose.replace(origin, 'REPLACE_ADDRESS').replace(config.token, 'REPLACE_KEY')
    assert(!template.includes(config.token))
    await writeFile(process.env.NODEHUB_PROBE_TEMPLATE, template, { mode: 0o600 })
  }
  await submit('完成')
  const before = await state()
  const report = () =>
    fetch(origin + '/api/probes/report', {
      method: 'POST',
      headers: {
        'Content-Type': 'application/json',
        'X-NodeHub': '1',
        Authorization: 'Bearer ' + config.token,
      },
      body: JSON.stringify({
        cpu: 18.7,
        memoryUsed: 1048576,
        memoryTotal: 4194304,
        diskUsed: 10,
        diskTotal: 100,
        uptime: 5710,
      }),
    })
  assert.equal((await report()).status, 200)
  assert.deepEqual(await state(), before)
  await page.reload()
  await page.getByText('18.7%', { exact: true }).waitFor()
  await layout(page)
  await press('资源趋势')
  await modal.getByRole('img', { name: '探针用量趋势图' }).waitFor()
  await layout(page)
  await press('关闭', modal.locator('.modal-foot'))
  await press('重置密钥')
  await modal.getByRole('checkbox').check()
  await submit('生成探针配置')
  await press('重置密钥', page.locator('.confirm-box'))
  await submit('完成')
  assert.equal((await report()).status, 401)
  await press('停用')
  await press('停用探针')
  await page.locator('.monitor .badge').filter({ hasText: '未接入' }).waitFor()
  // Two login screens can coexist before either one submits. Updating the
  // shared cookie must replace the other tab's view, including member-to-member.
  const tabs = await browser.newContext({ locale: 'zh-CN' })
  const first = await tabs.newPage()
  const second = await tabs.newPage()
  for (const tab of [first, second]) {
    tab.setDefaultTimeout(6000)
    tab.on('pageerror', (e) => errors.push(e.message))
    await tab.goto(origin)
    await tab.locator('input[name=username]').waitFor()
  }
  for (const [tab, username] of [
    [first, 'first-member'],
    [second, 'next-member'],
  ]) {
    const pwd = randomUUID()
    await call('users/save', { user: { name: username, limit: 2, subs: [] }, password: pwd })
    await tab.locator('input[name=username]').fill(username)
    await tab.getByPlaceholder('输入密码').fill(pwd)
    await press('登录控制台', tab)
    await tab.locator('.portal').getByText(username, { exact: false }).waitFor()
    await first.locator('.portal').getByText(username, { exact: false }).waitFor()
  }
  await press('退出登录', second)
  await first.getByPlaceholder('输入密码').waitFor()
  assert.equal(await first.locator('.portal').count(), 0)
  await tabs.close()
  console.log('✓ switching accounts and signing out update all tabs in the same browser')
  assert.deepEqual(errors, [])
  console.log(
    '✓ monitor setup, downloaded Compose and JSON, real report API, trends, key rotation and removal',
  )
} finally {
  await browser?.close()
  server.kill()
  await rm(dir, { recursive: true, force: true })
}
