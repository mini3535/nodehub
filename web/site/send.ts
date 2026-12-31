import { handshake, importHash, loginTimeout, loopback, onlineOrigin, type OnlineDraft } from '../src/online'

export function panelOrigin(input: string) {
  if (window.top !== window.self) throw new Error('请在单独的浏览器标签页中打开在线转换。')
  const raw = input.trim()
  if (!raw) throw new Error('请填写自己的 NodeHub 面板地址。只需配置文件时可直接下载。')
  const invalid = new Error('请填面板首页地址，可带端口。不要填节点、订阅链接、账号或密码。')
  if (raw.length > 512 || /[\s\\?@%]/.test(raw)) throw invalid
  const absolute = raw.includes('://') ? raw : 'https://' + raw
  if (
    !/^https?:\/\/[^/#]+\/?(?:#(?:convert|overview|subscriptions|settings|nodes|devices|servers|policies|chains|probes))?$/i.test(
      absolute,
    )
  )
    throw invalid
  let target: URL
  try {
    target = new URL(absolute)
  } catch {
    throw invalid
  }
  if (
    target.port === '0' ||
    target.origin === location.origin ||
    target.origin === onlineOrigin ||
    /:\/?(?:#.*)?$/.test(absolute)
  )
    throw invalid
  if (target.protocol !== 'https:' && !loopback(target.hostname))
    throw new Error('请使用 HTTPS 面板地址。HTTP 面板请直接打开，在「订阅转换」中粘贴节点。')
  if (location.origin !== onlineOrigin && !(loopback(location.hostname) && loopback(target.hostname)))
    throw new Error('请使用官方在线转换页，或直接在自己的面板中转换。')
  return target.origin
}

export type TransferState = 'connecting' | 'login' | 'sending' | 'accepted' | 'failed'
export function sendDraft(
  origin: string,
  draft: OnlineDraft,
  update: (state: TransferState, reason?: string) => void,
) {
  // Open synchronously on confirmation. Detach the opener BEFORE navigating
  // to the typed address. Only the public handshake ID appears in its fragment.
  const id = Array.from(crypto.getRandomValues(new Uint8Array(16)), (v) =>
    v.toString(16).padStart(2, '0'),
  ).join('')
  const panel = window.open('about:blank', '_blank')
  if (!panel) throw new Error('浏览器拦截了新窗口。请允许弹窗后重试，或复制节点链接到面板。')
  panel.opener = null
  panel.location.replace(origin + '/' + importHash + id)
  let finished = false
  let sent = false
  let port: MessagePort | undefined
  let deadline = Date.now() + 15000
  function stop() {
    if (finished) return
    finished = true
    window.clearInterval(timer)
    window.removeEventListener('message', connect)
    if (!sent) port?.postMessage('cancel')
    port?.close()
    port = undefined
  }
  function fail(reason: string) {
    stop()
    update('failed', reason)
  }
  function connect(event: MessageEvent) {
    if (
      finished ||
      port ||
      event.source !== panel ||
      event.origin !== origin ||
      event.data?.type !== handshake ||
      event.data.id !== id ||
      event.ports.length !== 1
    )
      return
    if (Date.now() > deadline || panel?.closed) return fail('连接已结束，请重试。')
    window.removeEventListener('message', connect)
    port = event.ports[0]
    deadline = Date.now() + loginTimeout
    update('login')
    port.onmessageerror = () => fail('面板连接中断，请重试。')
    port.onmessage = ({ data }) => {
      if (finished || !port) return
      if (Date.now() > deadline || panel?.closed) return fail('连接已结束，请重试。')
      if (data === 'ready' && !sent) {
        sent = true
        deadline = Date.now() + 10000
        update('sending')
        port.postMessage(draft)
      } else if (data === 'accepted' && sent) {
        stop()
        update('accepted')
      } else if (data === 'unavailable') {
        fail('请在正式面板中使用管理员账号登录，再重试。')
      } else if (data === 'cancel') {
        fail('面板未接收节点，请重新连接。')
      }
    }
  }
  window.addEventListener('message', connect)
  update('connecting')
  // Probe without a payload until the app has loaded its message listener.
  // A redirect, an old release or a closed window cannot receive the draft.
  const timer = window.setInterval(() => {
    if (panel.closed) return fail('面板窗口已关闭或连接受限。可复制节点链接，在面板中粘贴。')
    if (Date.now() > deadline) {
      if (sent) return fail('未收到接收确认，请先查看面板中的草稿。')
      return fail(
        port ? '等待管理员登录超时，请重试。' : '未连上面板。请核对网址，确认已升级至 v0.1.14 或更新版本。',
      )
    }
    if (!port) panel.postMessage({ type: handshake, id }, origin)
  }, 400)
  return stop
}
