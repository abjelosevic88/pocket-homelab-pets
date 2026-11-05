// A pet's weight over time: one 2px line in the accent colour, markers at
// each weighing, a recessive grid and a crosshair with the value on hover.
// Drawn in pixels for the measured width, so nothing stretches; labels are
// HTML. The list of weighings below it is the table view.
import { useEffect, useRef, useState } from 'react'
import { fmtDate } from '../lib/format'
import { weightText } from '../lib/pets'
import type { Weight } from '../lib/types'

const H = 160, PAD_L = 44, PAD_R = 12, PAD_T = 10, PAD_B = 22

export function WeightChart({ weights, unit }: { weights: Weight[]; unit: 'kg' | 'lb' }) {
  const box = useRef<HTMLDivElement>(null)
  const [w, setW] = useState(600)
  const [hover, setHover] = useState<number | null>(null)
  useEffect(() => {
    const el = box.current
    if (!el) return
    const ro = new ResizeObserver(e => setW(Math.max(240, Math.round(e[0].contentRect.width))))
    ro.observe(el)
    return () => ro.disconnect()
  }, [])
  const pts = [...weights].sort((a, b) => a.weighed_on.localeCompare(b.weighed_on))
  if (pts.length < 2) return null
  const conv = (kg: number) => unit === 'lb' ? kg * 2.20462 : kg
  const t = (d: string) => new Date(d + 'T00:00:00').getTime()
  const t0 = t(pts[0].weighed_on), t1 = t(pts[pts.length - 1].weighed_on)
  const vals = pts.map(p => conv(p.kg))
  let lo = Math.min(...vals), hi = Math.max(...vals)
  const span = Math.max(hi - lo, hi * 0.08, 0.1)
  lo = Math.max(0, lo - span * 0.25); hi = hi + span * 0.25
  const step = niceStep((hi - lo) / 3)
  lo = Math.floor(lo / step) * step; hi = Math.ceil(hi / step) * step
  const ticks: number[] = []
  for (let v = lo; v <= hi + step / 2; v += step) ticks.push(v)
  const x = (d: string) => PAD_L + ((t(d) - t0) / Math.max(1, t1 - t0)) * (w - PAD_L - PAD_R)
  const y = (v: number) => PAD_T + (1 - (v - lo) / (hi - lo)) * (H - PAD_T - PAD_B)
  const path = pts.map((p, i) => `${i ? 'L' : 'M'}${x(p.weighed_on).toFixed(1)},${y(conv(p.kg)).toFixed(1)}`).join('')
  const digits = hi < 5 ? 2 : 1
  const fmt = (v: number) => v.toLocaleString(undefined, { maximumFractionDigits: digits })
  const nearest = (px: number) => {
    let best = 0
    pts.forEach((p, i) => { if (Math.abs(x(p.weighed_on) - px) < Math.abs(x(pts[best].weighed_on) - px)) best = i })
    return best
  }
  const years = new Date(t1).getFullYear() !== new Date(t0).getFullYear()
  const h = hover != null ? pts[hover] : null
  return (
    <div className="wchart" ref={box} role="img" aria-label={`Weight from ${weightText(pts[0].kg, unit)} on ${pts[0].weighed_on} to ${weightText(pts[pts.length - 1].kg, unit)} on ${pts[pts.length - 1].weighed_on}`}>
      <svg width={w} height={H} onMouseLeave={() => setHover(null)}
        onMouseMove={e => { const r = (e.currentTarget as SVGSVGElement).getBoundingClientRect(); setHover(nearest(e.clientX - r.left)) }}
        onTouchStart={e => { const r = (e.currentTarget as SVGSVGElement).getBoundingClientRect(); setHover(nearest(e.touches[0].clientX - r.left)) }}>
        {ticks.map(v => <line key={v} className="wc-grid" x1={PAD_L} x2={w - PAD_R} y1={y(v)} y2={y(v)} />)}
        {h && <line className="wc-cross" x1={x(h.weighed_on)} x2={x(h.weighed_on)} y1={PAD_T} y2={H - PAD_B} />}
        <path className="wc-line" d={path} />
        {pts.map((p, i) => <circle key={p.id} className={`wc-dot ${hover === i ? 'hl' : ''}`} cx={x(p.weighed_on)} cy={y(conv(p.kg))} r={hover === i ? 5 : pts.length > 24 ? 0 : 3} />)}
      </svg>
      {ticks.map(v => <span key={v} className="wc-ylab" style={{ top: y(v) }}>{fmt(v)}</span>)}
      <span className="wc-xlab" style={{ left: PAD_L }}>{fmtDate(pts[0].weighed_on, years)}</span>
      <span className="wc-xlab end" style={{ right: PAD_R }}>{fmtDate(pts[pts.length - 1].weighed_on, years)}</span>
      {h && <div className="wc-tip" style={{ left: Math.min(Math.max(x(h.weighed_on), 70), w - 70), top: y(conv(h.kg)) }}>
        <b>{weightText(h.kg, unit)}</b><span>{fmtDate(h.weighed_on, true)}</span></div>}
    </div>
  )
}

function niceStep(v: number): number {
  if (v <= 0) return 1
  const p = Math.pow(10, Math.floor(Math.log10(v)))
  for (const m of [1, 2, 2.5, 5, 10]) if (m * p >= v) return m * p
  return 10 * p
}
