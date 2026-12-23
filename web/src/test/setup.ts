import { cleanup } from '@testing-library/react'
import { afterEach } from 'vitest'
import { installMatchMedia, setNarrowScreen } from './screen'

installMatchMedia()

afterEach(() => {
  cleanup()
  setNarrowScreen(false)
})
