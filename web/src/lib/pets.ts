// Names, icons and formatting for Pocket Pets' own words.
import { useCallback, useEffect, useState } from 'react'
import type { Care, CareStatus, Pet, Unit } from './types'
import { fmtDate } from './format'

export const SPECIES: { value: string; label: string; icon: string }[] = [
  { value: 'dog', label: 'Dog', icon: 'paw' }, { value: 'cat', label: 'Cat', icon: 'cat' }, { value: 'rabbit', label: 'Rabbit', icon: 'rabbit' },
  { value: 'rodent', label: 'Small pet (hamster, guinea pig)', icon: 'rat' }, { value: 'bird', label: 'Bird', icon: 'bird' }, { value: 'fish', label: 'Fish', icon: 'fish' },
  { value: 'reptile', label: 'Reptile', icon: 'turtle' }, { value: 'horse', label: 'Horse', icon: 'paw' }, { value: 'other', label: 'Other', icon: 'paw' },
]
export const SPECIES_NAME: Record<string, string> = Object.fromEntries(SPECIES.map(c => [c.value, c.label]))
export const SPECIES_ICON: Record<string, string> = Object.fromEntries(SPECIES.map(c => [c.value, c.icon]))

export const CARE_KINDS: { value: string; label: string; icon: string }[] = [
  { value: 'vaccine', label: 'Vaccine', icon: 'syringe' },
  { value: 'worming', label: 'Worming', icon: 'pill' },
  { value: 'flea_tick', label: 'Flea and tick', icon: 'bug' },
  { value: 'checkup', label: 'Check-up', icon: 'stethoscope' },
  { value: 'dental', label: 'Teeth', icon: 'smile' },
  { value: 'grooming', label: 'Grooming', icon: 'scissors' },
  { value: 'nails', label: 'Nails', icon: 'scissors' },
  { value: 'medication', label: 'Medicine', icon: 'pill' },
  { value: 'other', label: 'Other', icon: 'check-square' },
]
export const CARE_KIND_NAME: Record<string, string> = Object.fromEntries(CARE_KINDS.map(c => [c.value, c.label]))
export const CARE_KIND_ICON: Record<string, string> = Object.fromEntries(CARE_KINDS.map(c => [c.value, c.icon]))

export const RECORD_KINDS: { value: string; label: string; icon: string }[] = [
  { value: 'vet_visit', label: 'Vet visit', icon: 'stethoscope' },
  { value: 'vaccine', label: 'Vaccine', icon: 'syringe' },
  { value: 'treatment', label: 'Treatment', icon: 'bug' },
  { value: 'medication', label: 'Medicine', icon: 'pill' },
  { value: 'grooming', label: 'Grooming', icon: 'scissors' },
  { value: 'symptom', label: 'Symptom', icon: 'alert' },
  { value: 'test', label: 'Test or scan', icon: 'activity' },
  { value: 'surgery', label: 'Surgery', icon: 'heart' },
  { value: 'purchase', label: 'Food and supplies', icon: 'cart' },
  { value: 'other', label: 'Other', icon: 'note' },
]
export const RECORD_KIND_NAME: Record<string, string> = Object.fromEntries(RECORD_KINDS.map(c => [c.value, c.label]))
export const RECORD_KIND_ICON: Record<string, string> = Object.fromEntries(RECORD_KINDS.map(c => [c.value, c.icon]))

export const PRO_ROLES: { value: string; label: string; icon: string }[] = [
  { value: 'vet', label: 'Vet', icon: 'stethoscope' }, { value: 'groomer', label: 'Groomer', icon: 'scissors' }, { value: 'sitter', label: 'Sitter', icon: 'home' },
  { value: 'walker', label: 'Dog walker', icon: 'footprints' }, { value: 'boarding', label: 'Boarding', icon: 'bed' }, { value: 'trainer', label: 'Trainer', icon: 'target' },
  { value: 'shop', label: 'Shop', icon: 'store' }, { value: 'other', label: 'Other', icon: 'user' },
]
export const ROLE_NAME: Record<string, string> = Object.fromEntries(PRO_ROLES.map(c => [c.value, c.label]))
export const ROLE_ICON: Record<string, string> = Object.fromEntries(PRO_ROLES.map(c => [c.value, c.icon]))

export const UNITS: { value: Unit; label: string }[] = [{ value: 'day', label: 'days' }, { value: 'week', label: 'weeks' }, { value: 'month', label: 'months' }, { value: 'year', label: 'years' }]

/** "Every 3 months", "Every year", "Every day", "Once". */
export function repeatText(n: number, unit: string): string {
  if (!n) return 'Once'
  if (n === 1) return unit === 'day' ? 'Every day' : `Every ${unit}`
  return `Every ${n} ${unit}s`
}

export const STATUS_NAME: Record<CareStatus, string> = { overdue: 'Overdue', due: 'Due today', soon: 'Due soon', ok: 'Later', paused: 'Paused', done: 'Done' }

/** "3 days overdue", "today", "in 12 days", "on 4 Mar". */
export function dueText(j: Pick<Care, 'status' | 'days_left' | 'due_on'>): string {
  if (j.status === 'done') return 'Done'
  if (j.status === 'paused') return 'Paused'
  const d = j.days_left
  if (d < 0) return `${-d} ${-d === 1 ? 'day' : 'days'} overdue`
  if (d === 0) return 'Due today'
  if (d === 1) return 'Due tomorrow'
  if (d <= 31) return `In ${d} days`
  return `On ${fmtDate(j.due_on, d > 300)}`
}

/** "4 years", "7 months", "4 years 2 months" — "" without a birthday. */
export function ageText(p: Pick<Pet, 'age_years' | 'age_months'>, short = false): string {
  const y = p.age_years, m = p.age_months
  if (y == null || m == null) return ''
  if (y === 0) return `${m} ${m === 1 ? 'month' : 'months'}`
  const ys = `${y} ${y === 1 ? 'year' : 'years'}`
  return short || m === 0 || y >= 3 ? ys : `${ys} ${m} ${m === 1 ? 'month' : 'months'}`
}

/** A weight in the person's unit: "21.5 kg" or "47.4 lb". */
export function weightText(kg: number | null | undefined, unit: 'kg' | 'lb' = 'kg', signed = false): string {
  if (kg == null) return ''
  const v = unit === 'lb' ? kg * 2.20462 : kg
  const digits = Math.abs(v) < 2 ? 2 : 1
  const s = v.toLocaleString(undefined, { maximumFractionDigits: digits, minimumFractionDigits: 0 })
  return `${signed && v > 0 ? '+' : ''}${s} ${unit}`
}
/** A typed weight in the person's unit → kilograms. */
export function parseWeight(s: string, unit: 'kg' | 'lb' = 'kg'): number | null {
  const n = Number(s.trim().replace(',', '.'))
  if (!Number.isFinite(n) || n <= 0) return null
  return unit === 'lb' ? Math.round((n / 2.20462) * 1000) / 1000 : n
}

/** Minor units → "€1,234.50" in the currency. */
export function money(minor: number | null | undefined, currency = 'EUR', whole = false): string {
  const v = (minor || 0) / 100
  try {
    return new Intl.NumberFormat(undefined, { style: 'currency', currency, minimumFractionDigits: whole ? 0 : 2, maximumFractionDigits: whole ? 0 : 2 }).format(v)
  } catch {
    return `${v.toFixed(whole ? 0 : 2)} ${currency}`
  }
}

/** A typed amount ("12,50" or "12.50") → minor units, null when empty or bad. */
export function parseMoney(s: string): number | null {
  const t = s.trim().replace(/\s/g, '').replace(/,(\d{1,2})$/, '.$1').replace(/,/g, '')
  if (!t) return null
  const n = Number(t)
  if (!Number.isFinite(n) || n < 0) return null
  return Math.round(n * 100)
}
export const moneyInput = (minor: number | null | undefined) => minor == null || minor === 0 ? '' : (minor / 100).toFixed(2)

// ---- the pet filter (All pets, or one), kept per browser ----

const PET_KEY = 'ppt-pet'
export function usePetFilter(pets: Pet[] | null | undefined): [number, (id: number) => void] {
  const [id, setRaw] = useState(() => Number(localStorage.getItem(PET_KEY)) || 0)
  useEffect(() => {
    const h = () => setRaw(Number(localStorage.getItem(PET_KEY)) || 0)
    window.addEventListener('ppt:pet', h)
    return () => window.removeEventListener('ppt:pet', h)
  }, [])
  const set = useCallback((v: number) => { if (v) localStorage.setItem(PET_KEY, String(v)); else localStorage.removeItem(PET_KEY); setRaw(v); window.dispatchEvent(new CustomEvent('ppt:pet')) }, [])
  const valid = !pets || id === 0 || pets.some(p => p.id === id) ? id : 0
  return [valid, set]
}

/** Pets still with you (not archived, not passed away). */
export const livePets = (pets: Pet[] | null | undefined) => (pets || []).filter(p => !p.archived && !p.passed_on)
