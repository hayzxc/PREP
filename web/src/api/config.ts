export const API_BASE = '/api/v1'

export const mockEnabled = import.meta.env.VITE_API_MOCK === 'true'

const mockedPrefixes = ['/conversations', '/files', '/tasks', '/notifications', '/ws']

export function isMockedPath(path: string): boolean {
  return mockEnabled && mockedPrefixes.some((prefix) => path === prefix || path.startsWith(prefix + '/'))
}
