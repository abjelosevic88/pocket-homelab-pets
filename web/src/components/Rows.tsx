// The rows every list shares: care (with its Done button), log entries, pets.
import { useState } from 'react'
import { Link } from 'react-router-dom'
import { CARE_KIND_ICON, RECORD_KIND_ICON, RECORD_KIND_NAME, SPECIES_ICON, ageText, dueText, money, repeatText } from '../lib/pets'
import { fmtDate } from '../lib/format'
import type { Care, Pet, PetRecord } from '../lib/types'
import { shareLabel, useShareChoices } from '../pocket-ui/ShareSelect'
import { DoneModal } from './Forms'
import { Icon } from './icons'

const firstName = (n: string) => (n || '').split(/[\s@]/)[0]

/** "From Ana" on a pet someone shared with me, "Shared with Us two" on mine. */
export function useShareText(p?: Pick<Pet, 'share' | 'mine' | 'owner_name'>): string {
  const choices = useShareChoices()
  if (!p) return ''
  if (!p.mine) return `From ${firstName(p.owner_name)}`
  return p.share ? `Shared with ${shareLabel(p.share, choices)}` : ''
}

/** Who wrote an entry, on a pet more than one person looks after. */
export const byText = (r: { by_name: string }) => firstName(r.by_name)

export function StatusPill({ care }: { care: Pick<Care, 'status' | 'days_left' | 'due_on'> }) {
  const icon = care.status === 'overdue' ? 'alert' : care.status === 'due' ? 'clock' : care.status === 'paused' ? 'pause' : care.status === 'done' ? 'check' : 'calendar'
  return <span className={`pill st-${care.status}`}><Icon name={icon} size={12} />{dueText(care)}</span>
}

export function CareRow({ care, showPet = true, onChanged }: { care: Care; showPet?: boolean; onChanged?: () => void }) {
  const [done, setDone] = useState(false)
  const sub = [showPet && care.pet_name, repeatText(care.every_n, care.every_unit), care.pro_name].filter(Boolean).join(' · ')
  return (
    <div className="list-row care-row">
      <span className={`list-ico st-${care.status}`}><Icon name={CARE_KIND_ICON[care.kind] || 'check-square'} size={16} /></span>
      <Link to={`/care/${care.id}`} className="grow row-main">
        <span className="row-title">{care.title}</span>
        <span className="muted small ellipsis">{sub}</span>
      </Link>
      <StatusPill care={care} />
      {care.status !== 'done' && <button type="button" className="btn sm" onClick={() => setDone(true)} aria-label={`Mark ${care.title} done`}><Icon name="check" size={14} /><span className="hide-xs">Done</span></button>}
      {done && <DoneModal care={care} onClose={() => setDone(false)} onDone={onChanged} />}
    </div>
  )
}

export function RecordRow({ r, showPet = true, showBy = false }: { r: PetRecord; showPet?: boolean; showBy?: boolean }) {
  const sub = [fmtDate(r.date), RECORD_KIND_NAME[r.kind] || r.kind, showPet && r.pet_name, r.pro_name, showBy && byText(r)].filter(Boolean).join(' · ')
  return (
    <Link to={`/log/${r.id}`} className="list-row">
      <span className={`list-ico rk-${r.kind}`}><Icon name={RECORD_KIND_ICON[r.kind] || 'note'} size={16} /></span>
      <span className="grow row-main"><span className="row-title">{r.title}</span><span className="muted small ellipsis">{sub}</span></span>
      {r.money_tx_id && <Icon name="wallet" size={14} className="muted" title="Booked in Pocket Money" />}
      <span className="tnum row-amount">{r.cost ? money(r.cost, r.currency) : ''}</span>
    </Link>
  )
}

/** The round badge with the species' animal. */
export function PetBadge({ pet, size = 32 }: { pet: Pick<Pet, 'species' | 'name'>; size?: number }) {
  return <span className={`pet-badge sp-${pet.species}`} style={{ width: size, height: size }} aria-hidden="true"><Icon name={SPECIES_ICON[pet.species] || 'paw'} size={Math.round(size * 0.55)} /></span>
}

export function PetRow({ p }: { p: Pet }) {
  const gone = !!p.passed_on || p.archived
  const shared = useShareText(p)
  const sub = [p.breed || undefined, ageText(p, true), p.weight && `${p.weight.kg.toLocaleString(undefined, { maximumFractionDigits: 2 })} kg`, shared].filter(Boolean).join(' · ')
  return (
    <Link to={`/pets/${p.id}`} className={`list-row ${gone ? 'is-archived' : ''}`}>
      <PetBadge pet={p} />
      <span className="grow row-main"><span className="row-title">{p.name}{p.passed_on ? <span className="badge">in memory</span> : p.archived ? <span className="badge">archived</span> : null}</span><span className="muted small ellipsis">{sub}</span></span>
      {gone ? null : p.overdue > 0 ? <span className="pill st-overdue"><Icon name="alert" size={12} />{p.overdue} overdue</span>
        : p.due_soon > 0 ? <span className="pill st-soon"><Icon name="calendar" size={12} />{p.due_soon} soon</span>
        : p.next_due ? <span className="muted small hide-xs">next {fmtDate(p.next_due, false)}</span> : null}
    </Link>
  )
}
