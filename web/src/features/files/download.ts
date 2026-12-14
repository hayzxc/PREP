import { fileDownloadUrl, getFile } from '@/api/endpoints'

export async function startDownload(fileId: string): Promise<void> {
  await getFile(fileId)
  const link = document.createElement('a')
  link.href = fileDownloadUrl(fileId)
  link.rel = 'noopener'
  document.body.append(link)
  link.click()
  link.remove()
}
