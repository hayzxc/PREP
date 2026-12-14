import { parseBody } from './mention'

interface MessageBodyProps {
  body: string
  nameOf: (userId: string) => string
  selfId: string
}

export function MessageBody({ body, nameOf, selfId }: MessageBodyProps) {
  const segments = parseBody(body)
  return (
    <p className="text-sm break-words whitespace-pre-wrap">
      {segments.map((segment, index) =>
        segment.kind === 'text' ? (
          <span key={index}>{segment.text}</span>
        ) : (
          <span
            key={index}
            data-mention={segment.userId}
            className={
              segment.userId === selfId
                ? 'rounded bg-amber-100 px-0.5 font-medium text-amber-900'
                : 'rounded bg-sky-50 px-0.5 font-medium text-sky-800'
            }
          >
            @{nameOf(segment.userId)}
          </span>
        ),
      )}
    </p>
  )
}
