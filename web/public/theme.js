;(() => {
  let stored = null
  try {
    stored = localStorage.getItem('color-scheme')
  } catch {
    return
  }
  const meta = document.querySelector('meta[name="color-scheme"]')
  if (meta && (stored === 'light' || stored === 'dark')) {
    meta.content = stored
  }
})()
