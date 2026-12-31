import { onBeforeUnmount, ref, watch } from 'vue'
import { conversionStart, data, loaded, notify, page, session, startError } from './ui'
import { handshake, importHash, loginTimeout, loopback, onlineOrigin, validDraft } from './online'

// Only a fresh tab explicitly opened for this import participates. Normal panel
// tabs do not listen for messages. Consume the random correlation ID immediately.
export function receiveOnlineDraft() {
  const receiving = ref(false)
  const id = location.hash.slice(importHash.length)
  if (!location.hash.startsWith(importHash) || !/^[0-9a-f]{32}$/.test(id) || window.top !== window.self)
    return { receiving, cancel }
  history.replaceState(null, '', '#convert')
  if (location.protocol !== 'https:' && !loopback(location.hostname)) return { receiving, cancel }
  receiving.value = true
  let port: MessagePort | undefined
  let requested = false
  let timer = window.setTimeout(cancel, 20000)
  function finish(status: 'accepted' | 'cancel' | 'unavailable') {
    window.clearTimeout(timer)
    window.removeEventListener('message', connect)
    window.removeEventListener('pagehide', cancel)
    stop()
    port?.postMessage(status)
    port?.close()
    port = undefined
    receiving.value = false
  }
  function cancel() {
    if (receiving.value) finish('cancel')
  }
  function ready() {
    return (
      loaded.value &&
      !startError.value &&
      session.value.authenticated &&
      session.value.role === 'admin' &&
      !session.value.demo &&
      data.value.rev > 0 &&
      page.value === 'convert'
    )
  }
  function check() {
    if (!port || !loaded.value) return
    if (
      startError.value ||
      session.value.demo ||
      session.value.role === 'member' ||
      page.value !== 'convert'
    ) {
      if (session.value.demo || session.value.role === 'member')
        notify('未接收在线节点。请使用正式面板的管理员账号。', true)
      return finish('unavailable')
    }
    if (ready() && !requested) {
      requested = true
      port.postMessage('ready')
    }
  }
  function connect(event: MessageEvent) {
    if (!event.source || event.source === window || event.data?.type !== handshake || event.data.id !== id)
      return
    // Local development is limited to a loopback-to-loopback pair.
    if (
      event.origin !== onlineOrigin &&
      !(
        loopback(location.hostname) &&
        /^https?:\/\/(?:127\.0\.0\.1|localhost|\[::1\])(?::\d+)?$/.test(event.origin)
      )
    )
      return
    window.removeEventListener('message', connect)
    window.clearTimeout(timer)
    timer = window.setTimeout(cancel, loginTimeout)
    const channel = new MessageChannel()
    port = channel.port1
    port.onmessageerror = cancel
    port.onmessage = ({ data: draft }) => {
      if (!requested || !ready() || !validDraft(draft)) return cancel()
      // Populate the editor only. Even a valid draft cannot read remote sources,
      // call an API, or trigger publication without a local administrator click.
      conversionStart.value = {
        ids: [],
        text: draft.text,
        delivery: 'link',
        client: draft.client,
        template: draft.template,
      }
      finish('accepted')
    }
    const sender = event.source as Window
    sender.postMessage({ type: handshake, id }, event.origin, [channel.port2])
    check()
  }
  const stop = watch([loaded, startError, session, data, page], check)
  window.addEventListener('message', connect)
  window.addEventListener('pagehide', cancel)
  onBeforeUnmount(cancel)
  return { receiving, cancel }
}
