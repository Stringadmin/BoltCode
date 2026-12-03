export interface ReadingPosition {
  top: number
  anchor?: { turn: number; offset: number }
}

export function parseReadingPosition(raw: string): ReadingPosition | undefined {
  if (!raw) return
  try {
    const value = JSON.parse(raw) as Partial<ReadingPosition> | null
    if (!value || typeof value.top !== 'number' || !Number.isFinite(value.top) || value.top < 0) return
    const { anchor, top } = value
    if (anchor && Number.isInteger(anchor.turn) && anchor.turn >= 0 && Number.isFinite(anchor.offset)) {
      return { top, anchor }
    }
    return { top }
  } catch { /* Older or malformed local preferences should not block opening a chat. */ }
}

export function captureReadingPosition(region: HTMLElement): ReadingPosition {
  const top = Math.max(0, Math.round(region.scrollTop))
  const turns = region.querySelector('.message-stack')?.children
  if (!turns?.length) return { top }
  const edge = region.getBoundingClientRect().top
  // Turns are in transcript order. Find the first visible one without
  // measuring every reply in a long conversation.
  let low = 0
  let high = turns.length
  while (low < high) {
    const middle = (low + high) >>> 1
    if (turns[middle]!.getBoundingClientRect().bottom <= edge) low = middle + 1
    else high = middle
  }
  const item = turns[low]
  const index = item?.getAttribute('data-turn-index')
  if (!item || index == null) return { top }
  return { top, anchor: { turn: Number(index), offset: Math.round(edge - item.getBoundingClientRect().top) } }
}

export function restoreReadingPosition(region: HTMLElement, position: ReadingPosition) {
  const anchor = position.anchor
  const target = anchor && region.querySelector(`[data-turn-index="${anchor.turn}"]`)
  if (!target || !anchor) {
    region.scrollTop = position.top
    return
  }
  const bounds = target.getBoundingClientRect()
  // A folded tool output or a narrower window can change the turn's height.
  // Keep the saved turn in view even when its old internal offset is gone.
  const offset = Math.max(-region.clientHeight / 2, Math.min(anchor.offset, Math.max(0, bounds.height - 20)))
  region.scrollTop += bounds.top - region.getBoundingClientRect().top + offset
}
