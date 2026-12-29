export const permissions: Record<string, string> = {
  'read:jira-work': 'oauth.read',
  'write:jira-work': 'oauth.write',
  'read:jira-user': 'oauth.users',
  'manage:jira-project': 'oauth.projects',
  'manage:jira-configuration': 'oauth.config',
  'manage:jira-webhook': 'oauth.hooks',
  'send:gidora-development': 'oauth.development',
  'send:gidora-cards': 'oauth.cards',
  offline_access: 'oauth.offline',
}

const loopback = /^http:\/\/(127\.0\.0\.1|\[::1\])(:\d+)?(?=[/?]|$)/
export function validReturn(address: string) {
  if (address.length > 2048 || /[^!-~]|[\\#]/.test(address) || !URL.canParse(address)) return false
  if (!/^https:\/\/[^/]/.test(address) && !loopback.test(address)) return false
  const url = new URL(address)
  return !url.username && !url.password && url.port !== '0' && !['code', 'state', 'error', 'iss'].some((key) => url.searchParams.has(key))
}

export function registeredReturn(address: string, registered: string[]) {
  if (!validReturn(address)) return false
  const withoutPort = (value: string) => value.replace(loopback, 'http://$1')
  return registered.some((value) => withoutPort(address) === withoutPort(value))
}
