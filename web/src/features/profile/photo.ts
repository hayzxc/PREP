const MAX_SOURCE_BYTES = 20 * 1024 * 1024
const SIDE = 512

export class PhotoError extends Error {}

export async function preparePhoto(file: File): Promise<Blob> {
  if (file.type !== 'image/jpeg' && file.type !== 'image/png') {
    throw new PhotoError('Foto harus JPG atau PNG.')
  }
  if (file.size > MAX_SOURCE_BYTES) {
    throw new PhotoError('Ukuran foto maksimal 20 MB.')
  }
  let bitmap: ImageBitmap
  try {
    bitmap = await createImageBitmap(file, { imageOrientation: 'from-image' })
  } catch {
    throw new PhotoError('Foto tidak bisa dibaca. Coba foto lain.')
  }
  const canvas = document.createElement('canvas')
  canvas.width = SIDE
  canvas.height = SIDE
  const context = canvas.getContext('2d')
  if (context === null) {
    throw new PhotoError('Browser ini tidak bisa memproses foto.')
  }
  const side = Math.min(bitmap.width, bitmap.height)
  context.fillStyle = '#ffffff'
  context.fillRect(0, 0, SIDE, SIDE)
  context.drawImage(bitmap, (bitmap.width - side) / 2, (bitmap.height - side) / 2, side, side, 0, 0, SIDE, SIDE)
  bitmap.close()
  const blob = await new Promise<Blob | null>((resolve) => {
    canvas.toBlob(resolve, 'image/jpeg', 0.9)
  })
  if (blob === null) {
    throw new PhotoError('Foto tidak bisa diproses. Coba foto lain.')
  }
  return blob
}
