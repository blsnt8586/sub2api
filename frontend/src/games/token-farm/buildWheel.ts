type Point = { x: number; y: number }
type Bounds = { width: number; top: number; bottom: number }

// Keep the three placement controls together, leaving the tile and the other side open for retargeting.
export function placementArc(anchor: Point, bounds: Bounds, size: { width: number; height: number }) {
  const gap = 18, pad = 6
  const above = anchor.y - bounds.top, below = bounds.bottom - anchor.y
  const side = above >= size.height + gap + pad || above > below ? 'above' : 'below'
  const clamp = (n: number, min: number, max: number) => Math.max(min, Math.min(n, max))
  return {
    side,
    x: clamp(anchor.x - size.width / 2, pad, bounds.width - size.width - pad),
    y: clamp(side === 'above' ? anchor.y - gap - size.height : anchor.y + gap,
      bounds.top + pad, bounds.bottom - size.height - pad)
  }
}

// Prefer left, top, right, bottom. At an edge, use the free arc on the map side.
export function buildWheelPoints(anchor: Point | null, bounds: Bounds): Point[] | null {
  if (!anchor) return null
  const points: Point[] = []
  for (const direction of [8, 12, 0, 4]) {
    let slot: Point | undefined
    for (const radius of [60, 120, 165]) {
      for (const offset of [0, -1, 1, -2, 2, -3, 3, -4, 4, -5, 5, -6, 6, -7, 7, 8]) {
        const angle = (direction + offset) * Math.PI / 8
        const x = Math.round(anchor.x + radius * Math.cos(angle))
        const y = Math.round(anchor.y + radius * Math.sin(angle))
        if (x < 28 || x > bounds.width - 28 || y < bounds.top + 28 || y > bounds.bottom - 28) continue
        if (points.some(p => Math.abs(p.x - x) < 50 && Math.abs(p.y - y) < 50)) continue
        slot = { x, y }; break
      }
      if (slot) break
    }
    if (!slot) return null
    points.push(slot)
  }
  return points
}
