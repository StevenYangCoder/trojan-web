export const apiBase = (globalThis.document?.documentElement?.dataset?.apiBase || import.meta.env?.VITE_API_BASE_URL || '/api').replace(/\/$/, '')

// resolveAPIURL 统一处理同源反向代理和独立 API 域名。
export function resolveAPIURL(base, path, origin) {
  return new URL(`${base.replace(/\/$/, '')}/${path.replace(/^\//, '')}`, origin).href
}

export function apiURL(path) { return resolveAPIURL(apiBase, path, window.location.origin) }

export function websocketURL(path, query) {
  const base = import.meta.env?.VITE_WS_BASE_URL || apiBase
  const url = new URL(resolveAPIURL(base, path, window.location.origin))
  url.protocol = url.protocol === 'https:' || url.protocol === 'wss:' ? 'wss:' : 'ws:'
  url.search = new URLSearchParams(query).toString()
  return url.href
}
