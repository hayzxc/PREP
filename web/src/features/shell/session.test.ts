import { expect, it } from 'vitest'
import { createAppQueryClient } from '@/api/queries'
import { toastInfo, useToastStore } from '@/stores/toast'
import { discardSessionData } from './session'

it('toast sesi lama dikosongkan saat data sesi dibuang', () => {
  toastInfo('rahasia.pdf terkirim ke 1 orang.')
  discardSessionData(createAppQueryClient())
  expect(useToastStore.getState().toasts).toEqual([])
})
