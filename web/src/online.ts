// An import is a one-way, in-memory draft. No session, URL or issuance result
// ever travels back to the public converter.
export type OnlineDraft = { text: string; client: string; template: string }
export const onlineOrigin = 'https://mini3535.github.io'
export const handshake = 'nodehub:online:v1'
export const importHash = '#online-'
export const loginTimeout = 3 * 60 * 1000
export const loopback = (host: string) => ['127.0.0.1', '[::1]', 'localhost'].includes(host)

export function validDraft(draft: unknown): draft is OnlineDraft {
  if (!draft || typeof draft !== 'object') return false
  const { text, client, template } = draft as OnlineDraft
  if (
    typeof text !== 'string' ||
    text.length > 2097152 ||
    new TextEncoder().encode(text).length > 2097152 ||
    !['mihomo', 'verge', 'flclash', 'nikki', 'party', 'singbox', 'v2ray', 'rocket', 'links'].includes(
      client,
    ) ||
    !['select', 'speed', 'backup', 'provider'].includes(template)
  )
    return false
  const lines = text.split('\n')
  return (
    lines.length <= 3000 &&
    lines.every(
      (line) =>
        line.length <= 16384 &&
        !line.includes('|') &&
        /^(?:vless|vmess|trojan|anytls|ss|socks5|hysteria2|tuic):\/\/\S+$/.test(line),
    )
  )
}
