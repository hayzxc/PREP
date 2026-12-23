import { create } from 'zustand'

export type Theme = 'system' | 'light' | 'dark'

// public/theme.js reads the same key before the app loads.
const STORAGE_KEY = 'color-scheme'

interface ThemeState {
  theme: Theme
  setTheme: (theme: Theme) => void
}

function parseTheme(value: string | null): Theme {
  return value === 'light' || value === 'dark' ? value : 'system'
}

function readStored(): Theme {
  try {
    return parseTheme(localStorage.getItem(STORAGE_KEY))
  } catch {
    return 'system'
  }
}

function store(theme: Theme): void {
  try {
    if (theme === 'system') {
      localStorage.removeItem(STORAGE_KEY)
    } else {
      localStorage.setItem(STORAGE_KEY, theme)
    }
  } catch {
    // Site data can be blocked by the browser; the theme still applies until the page is closed.
  }
}

function apply(theme: Theme): void {
  document.querySelector('meta[name="color-scheme"]')?.setAttribute('content', theme === 'system' ? 'light dark' : theme)
}

export const useThemeStore = create<ThemeState>()((set) => ({
  theme: readStored(),
  setTheme: (theme) => {
    store(theme)
    apply(theme)
    set({ theme })
  },
}))

window.addEventListener('storage', (event) => {
  if (event.key === STORAGE_KEY || event.key === null) {
    const theme = event.key === null ? 'system' : parseTheme(event.newValue)
    apply(theme)
    useThemeStore.setState({ theme })
  }
})
