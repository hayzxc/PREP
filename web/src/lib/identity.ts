const identityClasses = [
  'bg-identity-1 text-identity-1-foreground',
  'bg-identity-2 text-identity-2-foreground',
  'bg-identity-3 text-identity-3-foreground',
  'bg-identity-4 text-identity-4-foreground',
  'bg-identity-5 text-identity-5-foreground',
  'bg-identity-6 text-identity-6-foreground',
  'bg-identity-7 text-identity-7-foreground',
  'bg-identity-8 text-identity-8-foreground',
] as const

const identityTextClasses = [
  'text-identity-1-foreground',
  'text-identity-2-foreground',
  'text-identity-3-foreground',
  'text-identity-4-foreground',
  'text-identity-5-foreground',
  'text-identity-6-foreground',
  'text-identity-7-foreground',
  'text-identity-8-foreground',
] as const

function indexOf(id: string): number {
  let hash = 0
  for (const letter of id) {
    hash = (hash * 31 + (letter.codePointAt(0) ?? 0)) >>> 0
  }
  return hash % identityClasses.length
}

export function identityClass(id: string): string {
  return identityClasses[indexOf(id)] ?? identityClasses[0]
}

export function identityTextClass(id: string): string {
  return identityTextClasses[indexOf(id)] ?? identityTextClasses[0]
}
