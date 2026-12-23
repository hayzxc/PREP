let narrow = false

export function setNarrowScreen(value: boolean): void {
  narrow = value
}

export function installMatchMedia(): void {
  Object.defineProperty(window, 'matchMedia', {
    value: (query: string) =>
      Object.assign(new EventTarget(), { media: query, matches: narrow && query.includes('width <') }),
  })
}
