import { strict as assert } from 'node:assert'
import { readFile } from 'node:fs/promises'

// One fictional Shadowrocket node. Exercise the server and the offline Wasm engine
// through the same UI. The browser must never request a node endpoint.
export async function checkEncodedVLESS(page, input) {
  const converter = page.locator('.converter')
  const action = (name) => converter.getByRole('button', { name, exact: true })
  const alert = converter.getByRole('alert')
  const uuid = '12345678-1234-4234-9234-000000000345'
  const authority = Buffer.from('none:' + uuid + '@router.example.invalid:1443').toString('base64')
  const key = 'MDEyMzQ1Njc4OWFiY2RlZjAxMjM0NTY3ODlhYmNkZWY'
  const link =
    'vless://' +
    authority +
    '?remarks=%E7%A4%BA%E4%BE%8B%20A&tls=1&peer=cdn.example.invalid&udp=1&xtls=2&pbk=' +
    key +
    '&sid=0123abcdef&fingerprint=chrome'
  await converter.getByLabel('目标客户端').selectOption('mihomo')
  await converter.getByLabel('转换模板').selectOption('select')
  await input.fill('\n' + link.replace('&pbk=' + key, ''))
  await action('预览配置').click()
  await alert.waitFor()
  assert.match(await alert.innerText(), /第 2 行.*缺少公钥 pbk/)
  assert(!(await alert.innerText()).includes(authority))
  assert(await action('下载配置').isDisabled())
  await action('定位输入').click()
  assert(
    await input.evaluate(
      (e) => document.activeElement === e && e.selectionStart === 1 && e.selectionEnd === e.value.length,
    ),
  )
  await input.fill(link)
  await action('预览配置').click()
  await converter.getByText('有效 1', { exact: true }).waitFor()
  assert.equal(await alert.count(), 0)
  const preview = await converter.locator('pre').innerText()
  assert(preview.includes('示例 A') && preview.includes('xtls-rprx-vision'))
  for (const secret of [uuid, key, authority, '0123abcdef']) assert(!preview.includes(secret))
  await action('放大预览').click()
  const enlarged = converter.getByRole('dialog', { name: '脱敏预览' })
  await enlarged.waitFor()
  assert.equal(await enlarged.locator('pre').innerText(), preview)
  await page.keyboard.press('Escape')
  await enlarged.waitFor({ state: 'hidden' })
  const [file] = await Promise.all([page.waitForEvent('download'), action('下载配置').click()])
  assert.equal(file.suggestedFilename(), 'nodehub-full.yaml')
  const yaml = await readFile(await file.path(), 'utf8')
  for (const field of [
    uuid,
    key,
    '0123abcdef',
    'tls: true',
    'udp: true',
    'servername: cdn.example.invalid',
    'client-fingerprint: chrome',
    'flow: xtls-rprx-vision',
    'reality-opts:',
    'proxy-groups:',
  ])
    assert(yaml.includes(field), field)
  return yaml
}
