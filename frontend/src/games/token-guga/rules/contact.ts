/** Time of first contact along a finite segment, in [0,1]. Infinity means miss. */
export function boxContact(x: number, z: number, dx: number, dz: number, rx: number, rz: number): number {
  let near = 0, far = 1
  if (dx === 0) { if (Math.abs(x) > rx) return Infinity }
  else {
    const a = (-rx - x) / dx, b = (rx - x) / dx
    near = Math.max(near, Math.min(a, b)); far = Math.min(far, Math.max(a, b))
  }
  if (dz === 0) { if (Math.abs(z) > rz) return Infinity }
  else {
    const a = (-rz - z) / dz, b = (rz - z) / dz
    near = Math.max(near, Math.min(a, b)); far = Math.min(far, Math.max(a, b))
  }
  return near <= far ? near : Infinity
}
export function ovalContact(x: number, z: number, dx: number, dz: number, rx: number, rz: number): number {
  x /= rx; z /= rz; dx /= rx; dz /= rz
  const c = x*x + z*z - 1
  if (c <= 0) return 0
  const a = dx*dx + dz*dz, b = x*dx + z*dz, d = b*b - a*c
  if (a === 0 || b >= 0 || d < 0) return Infinity
  const t = c / (-b + Math.sqrt(d))
  return t <= 1 ? t : Infinity
}
