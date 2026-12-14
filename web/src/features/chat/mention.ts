export type BodySegment = { kind: 'text'; text: string } | { kind: 'mention'; userId: string }

const mentionPattern = /<@([0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12})>/g

export function parseBody(body: string): BodySegment[] {
  const segments: BodySegment[] = []
  let cursor = 0
  for (const match of body.matchAll(mentionPattern)) {
    const userId = match[1]
    if (userId === undefined) {
      continue
    }
    if (match.index > cursor) {
      segments.push({ kind: 'text', text: body.slice(cursor, match.index) })
    }
    segments.push({ kind: 'mention', userId: userId.toLowerCase() })
    cursor = match.index + match[0].length
  }
  if (cursor < body.length) {
    segments.push({ kind: 'text', text: body.slice(cursor) })
  }
  return segments
}

export function mentionsUser(body: string, userId: string): boolean {
  const target = userId.toLowerCase()
  return parseBody(body).some((segment) => segment.kind === 'mention' && segment.userId === target)
}

export function bodyToPlainText(body: string, nameOf: (userId: string) => string): string {
  return parseBody(body)
    .map((segment) => (segment.kind === 'text' ? segment.text : `@${nameOf(segment.userId)}`))
    .join('')
}

export interface MentionPick {
  userId: string
  name: string
}

export function encodeMentions(text: string, picks: readonly MentionPick[]): string {
  const ordered = [...picks].sort((a, b) => b.name.length - a.name.length)
  let result = text
  for (const pick of ordered) {
    result = result.split(`@${pick.name}`).join(`<@${pick.userId}>`)
  }
  return result
}

export function activeMentionQuery(textBeforeCursor: string): string | null {
  const match = /(?:^|\s)@([^\s@<>]{0,30})$/.exec(textBeforeCursor)
  return match?.[1] ?? null
}
