import { fetchTransport, toApiError } from '@/api/client'
import { isMockedPath } from '@/api/config'
import { fileDownloadUrl, getFile } from '@/api/endpoints'

function clickLink(href: string, name?: string): void {
  const link = document.createElement('a')
  link.href = href
  if (name !== undefined) {
    link.download = name
  }
  link.rel = 'noopener'
  document.body.append(link)
  link.click()
  link.remove()
}

export async function startDownload(fileId: string): Promise<void> {
  if (import.meta.env.VITE_API_MOCK === 'true' && isMockedPath('/files')) {
    const mock = await import('@/api/mock/server')
    const result = await mock.downloadMockFile(fileId, fetchTransport)
    if ('blob' in result) {
      const url = URL.createObjectURL(result.blob)
      clickLink(url, result.name)
      window.setTimeout(() => {
        URL.revokeObjectURL(url)
      }, 10000)
      return
    }
    throw toApiError(result)
  }
  await getFile(fileId)
  clickLink(fileDownloadUrl(fileId))
}
