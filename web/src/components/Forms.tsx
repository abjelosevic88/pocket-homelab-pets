// Every add/edit dialog: a log entry, care, "done", a pet, a weight, a vet
// or sitter, and papers kept with them.
import React, { useEffect, useState } from 'react'
import { api, V1 } from '../lib/api'
import { ShareSelect } from '../pocket-ui/ShareSelect'
import { useApp } from '../lib/app-context'
import { announceChange, useData } from '../lib/data'
import { todayISO } from '../lib/format'
import { CARE_KINDS, PRO_ROLES, RECORD_KINDS, ROLE_NAME, SPECIES, UNITS, livePets, money, moneyInput, parseMoney, parseWeight, repeatText, weightText } from '../lib/pets'
import type { Attachment, Care, ContactItem, DocumentItem, MoneyResult, Pet, PetRecord, Picked, Pro, Suggestion, Weight } from '../lib/types'
import { CoreHint, Field, Loading, Modal, Segmented, errMsg, useDebounce, useToast } from './ui'
import { Select } from './Select'
import { Icon } from './icons'

const opt = (id: number | null | undefined) => id ? String(id) : ''
const idOf = (v: string) => v ? Number(v) : null

function Actions({ onClose, busy, label, danger }: { onClose: () => void; busy: boolean; label: string; danger?: React.ReactNode }) {
  return <div className="form-actions">{danger}<span className="grow" /><button type="button" className="btn" onClick={onClose}>Cancel</button><button className="btn primary" disabled={busy}>{busy ? 'Saving…' : label}</button></div>
}

function PetSelect({ value, onChange }: { value: number; onChange: (id: number) => void }) {
  const { pets } = useData()
  const live = livePets(pets)
  const first = live[0]?.id
  useEffect(() => { if (!value && first) onChange(first) }, [value, first]) // eslint-disable-line react-hooks/exhaustive-deps
  if (!pets || (live.length <= 1 && live.some(p => p.id === value))) return null
  return <Field group label="Pet"><Select ariaLabel="Pet" value={opt(value)} onChange={v => onChange(Number(v))} options={(pets || []).filter(p => (!p.archived && !p.passed_on) || p.id === value).map(p => ({ value: String(p.id), label: p.name }))} /></Field>
}

function ProSelect({ value, onChange, label = 'Vet or helper (optional)' }: { value: number | null; onChange: (id: number | null) => void; label?: string }) {
  const { pros } = useData()
  return <Field group label={label}><Select ariaLabel="Vet or helper" value={opt(value)} onChange={v => onChange(idOf(v))} clearLabel="Nobody / myself" placeholder="Nobody / myself"
    options={pros.map(p => ({ value: String(p.id), label: p.name, hint: ROLE_NAME[p.role] || p.role }))} /></Field>
}

/** "Create a transaction in Pocket Money": greyed out with why when Money is not reachable. */
export function MoneyTick({ checked, onChange, booked }: { checked: boolean; onChange: (v: boolean) => void; booked?: boolean }) {
  const { settings } = useApp()
  if (!settings) return null
  const coreOn = settings.core_configured && settings.core_registered !== false
  if (settings.money_mode === 'off') return null
  if (booked) return <p className="muted small row" style={{ gap: 6 }}><Icon name="wallet" size={14} />Booked in Pocket Money; changes to the date, cost and title go there too.</p>
  const ready = settings.money_via !== ''
  return (
    <div className="stack tight">
      <label className={`check-row ${ready ? '' : 'disabled'}`} title={ready ? '' : settings.money_detail}>
        <input type="checkbox" checked={ready && checked} disabled={!ready} onChange={e => onChange(e.target.checked)} />
        <span><Icon name="wallet" size={14} /> Create a transaction in Pocket Money</span>
      </label>
      {!ready && <p className="muted small">{settings.money_detail ? `Pocket Money is not connected: ${settings.money_detail}.` : 'Connect Pocket Money in Settings → Connected apps.'}</p>}
      {!ready && !coreOn && settings.money_mode === 'core' && <CoreHint />}
    </div>
  )
}

function moneyToast(toast: ReturnType<typeof useToast>['toast'], m?: MoneyResult) {
  if (!m || m.skipped) return
  if (m.ok) toast(`Booked in Pocket Money${m.account ? ` on ${m.account}` : ''}`)
  else toast(`Saved, but Pocket Money said: ${m.error}`, 'err')
}

const holds = (kind: string) => kind === 'vaccine' || kind === 'treatment' || kind === 'medication'

// ---------- the log ----------

export function RecordModal({ record, preset, onClose, onSaved }: { record?: PetRecord; preset?: Partial<PetRecord>; onClose: () => void; onSaved?: (r: PetRecord) => void }) {
  const { pets } = useData()
  const { settings } = useApp()
  const { toast } = useToast()
  const start = record || preset || {}
  const [f, setF] = useState({ pet_id: start.pet_id || livePets(pets)[0]?.id || 0, pro_id: start.pro_id ?? null, date: start.date || todayISO(), kind: start.kind || 'vet_visit',
    title: start.title || '', notes: start.notes || '', valid_until: start.valid_until || '', cost: moneyInput(start.cost) })
  const [book, setBook] = useState(settings?.money_book ?? true)
  const [busy, setBusy] = useState(false)
  const currency = pets?.find(p => p.id === f.pet_id)?.currency || settings?.currency || 'EUR'
  const save = async (e: React.FormEvent) => {
    e.preventDefault()
    const cost = parseMoney(f.cost)
    if (f.cost.trim() && cost == null) { toast('The cost is a number like 45 or 89.90', 'err'); return }
    setBusy(true)
    const body = { pet_id: f.pet_id, pro_id: f.pro_id, date: f.date, kind: f.kind, title: f.title, notes: f.notes, valid_until: holds(f.kind) ? f.valid_until : '', cost: cost || 0, money: record ? undefined : book }
    try {
      const r = record ? await api.put<{ record: PetRecord; money?: MoneyResult }>(`${V1}/records/${record.id}`, body) : await api.post<{ record: PetRecord; money?: MoneyResult }>(`${V1}/records`, body)
      toast(record ? 'Saved' : 'Added to the log'); moneyToast(toast, r.money); announceChange(); onSaved?.(r.record); onClose()
    } catch (err) { toast(errMsg(err), 'err') } finally { setBusy(false) }
  }
  return (
    <Modal title={record ? 'Edit log entry' : 'Add to the log'} onClose={onClose}>
      <form onSubmit={save} className="grid form-grid">
        <Field label="What happened"><input value={f.title} onChange={e => setF({ ...f, title: e.target.value })} required maxLength={200} autoFocus placeholder="Yearly check-up" /></Field>
        <div className="two-col tight">
          <Field group label="Kind"><Select ariaLabel="Kind" value={f.kind} onChange={v => setF({ ...f, kind: v })} options={RECORD_KINDS.map(k => ({ value: k.value, label: k.label }))} /></Field>
          <PetSelect value={f.pet_id} onChange={id => setF({ ...f, pet_id: id })} />
        </div>
        <div className="two-col tight">
          <Field label="Date"><input type="date" value={f.date} onChange={e => setF({ ...f, date: e.target.value })} required /></Field>
          <Field label={`Cost (${currency})`}><input inputMode="decimal" value={f.cost} onChange={e => setF({ ...f, cost: e.target.value })} placeholder="0.00" /></Field>
        </div>
        {holds(f.kind) && <Field label="Holds until (optional)" help="What the passport or the box says. You get a reminder before it runs out."><input type="date" value={f.valid_until} onChange={e => setF({ ...f, valid_until: e.target.value })} /></Field>}
        <ProSelect value={f.pro_id} onChange={id => setF({ ...f, pro_id: id })} />
        <Field label="Notes"><textarea rows={3} value={f.notes} onChange={e => setF({ ...f, notes: e.target.value })} placeholder="What the vet said, the medicine and dose, what to watch…" /></Field>
        {(parseMoney(f.cost) || 0) > 0 && <MoneyTick checked={book} onChange={setBook} booked={!!record?.money_tx_id} />}
        <Actions onClose={onClose} busy={busy} label={record ? 'Save' : 'Add to the log'} />
      </form>
    </Modal>
  )
}

// ---------- care ----------

export function CareModal({ care, preset, onClose, onSaved }: { care?: Care; preset?: Partial<Care>; onClose: () => void; onSaved?: (c: Care) => void }) {
  const { pets } = useData()
  const { toast } = useToast()
  const start = care || preset || {}
  const [f, setF] = useState({ pet_id: start.pet_id || livePets(pets)[0]?.id || 0, pro_id: start.pro_id ?? null, kind: start.kind || 'other', title: start.title || '', notes: start.notes || '',
    once: care ? care.every_n === 0 : false, every_n: String(start.every_n || 1), every_unit: start.every_unit || 'month', due_on: start.due_on || todayISO(),
    soon_days: String(start.soon_days ?? 7), est: moneyInput(start.est_cost), paused: !!start.paused })
  const [busy, setBusy] = useState(false)
  const currency = pets?.find(p => p.id === f.pet_id)?.currency || 'EUR'
  const save = async (e: React.FormEvent) => {
    e.preventDefault(); setBusy(true)
    const body = { pet_id: f.pet_id, pro_id: f.pro_id, kind: f.kind, title: f.title, notes: f.notes, every_n: f.once ? 0 : Number(f.every_n) || 1, every_unit: f.every_unit,
      due_on: f.due_on, soon_days: Number(f.soon_days) || 0, est_cost: parseMoney(f.est), paused: f.paused }
    try {
      const c = care ? await api.put<Care>(`${V1}/care/${care.id}`, body) : await api.post<Care>(`${V1}/care`, body)
      toast(care ? 'Saved' : 'Care added'); announceChange(); onSaved?.(c); onClose()
    } catch (err) { toast(errMsg(err), 'err') } finally { setBusy(false) }
  }
  return (
    <Modal title={care ? 'Edit care' : 'Add care'} onClose={onClose}>
      <form onSubmit={save} className="grid form-grid">
        <Field label="What to do"><input value={f.title} onChange={e => setF({ ...f, title: e.target.value })} required maxLength={160} autoFocus placeholder="Worming tablet" /></Field>
        <div className="two-col tight">
          <Field group label="Kind"><Select ariaLabel="Kind" value={f.kind} onChange={v => setF({ ...f, kind: v })} options={CARE_KINDS.map(k => ({ value: k.value, label: k.label }))} /></Field>
          <PetSelect value={f.pet_id} onChange={id => setF({ ...f, pet_id: id })} />
        </div>
        <Field group label="How often"><Segmented value={f.once ? 'once' : 'repeat'} onChange={v => setF({ ...f, once: v === 'once' })} options={[{ value: 'repeat', label: 'Comes back' }, { value: 'once', label: 'Once' }]} /></Field>
        {!f.once && <div className="row every-row"><span className="muted">Every</span><input type="number" min={1} max={1000} value={f.every_n} onChange={e => setF({ ...f, every_n: e.target.value })} className="num-sm" aria-label="Every" />
          <Select ariaLabel="Unit" value={f.every_unit} onChange={v => setF({ ...f, every_unit: v as Care['every_unit'] })} options={UNITS.map(u => ({ value: u.value, label: u.label }))} /></div>}
        <div className="two-col tight">
          <Field label={care ? 'Next due' : 'First due'}><input type="date" value={f.due_on} onChange={e => setF({ ...f, due_on: e.target.value })} required /></Field>
          <Field label="Remind me (days before)"><input type="number" min={0} max={365} value={f.soon_days} onChange={e => setF({ ...f, soon_days: e.target.value })} /></Field>
        </div>
        <div className="two-col tight">
          <ProSelect value={f.pro_id} onChange={id => setF({ ...f, pro_id: id })} label="Usually done by (optional)" />
          <Field label={`Usual cost (${currency}, optional)`}><input inputMode="decimal" value={f.est} onChange={e => setF({ ...f, est: e.target.value })} placeholder="0.00" /></Field>
        </div>
        <Field label="Notes"><textarea rows={3} value={f.notes} onChange={e => setF({ ...f, notes: e.target.value })} placeholder="Which product, the dose for the weight, what to bring" /></Field>
        {care && <label className="check-row"><input type="checkbox" checked={f.paused} onChange={e => setF({ ...f, paused: e.target.checked })} />Paused (no reminders, off the calendar)</label>}
        <Actions onClose={onClose} busy={busy} label={care ? 'Save' : 'Add care'} />
      </form>
    </Modal>
  )
}

/** "I did it": the date, what it cost, who did it, until when it holds, a note. */
export function DoneModal({ care, onClose, onDone }: { care: Care; onClose: () => void; onDone?: () => void }) {
  const { settings } = useApp()
  const { toast } = useToast()
  const vaccine = care.kind === 'vaccine'
  const [f, setF] = useState({ date: todayISO(), cost: moneyInput(care.est_cost), pro_id: care.pro_id, notes: '', log: care.every_unit !== 'day', valid_until: '' })
  const [book, setBook] = useState(settings?.money_book ?? true)
  const [busy, setBusy] = useState(false)
  const save = async (e: React.FormEvent) => {
    e.preventDefault()
    const cost = parseMoney(f.cost)
    if (f.cost.trim() && cost == null) { toast('The cost is a number like 45 or 89.90', 'err'); return }
    setBusy(true)
    try {
      const r = await api.post<{ care: Care; money?: MoneyResult }>(`${V1}/care/${care.id}/done`, { date: f.date, cost: cost || 0, pro_id: f.pro_id, notes: f.notes, log: f.log, valid_until: f.valid_until, money: book })
      toast(care.every_n ? `Done. Next time: ${r.care.due_on}` : 'Done'); moneyToast(toast, r.money); announceChange(); onDone?.(); onClose()
    } catch (err) { toast(errMsg(err), 'err') } finally { setBusy(false) }
  }
  return (
    <Modal title={`Done: ${care.title}`} onClose={onClose} size="sm">
      <form onSubmit={save} className="grid form-grid">
        <p className="muted small">{care.pet_name} · {repeatText(care.every_n, care.every_unit)}{care.every_n ? ': the next date is counted from the day you did it.' : '.'}</p>
        <div className="two-col tight">
          <Field label="When"><input type="date" value={f.date} max={todayISO()} onChange={e => setF({ ...f, date: e.target.value })} required /></Field>
          <Field label={`Cost (${care.currency})`}><input inputMode="decimal" value={f.cost} onChange={e => setF({ ...f, cost: e.target.value })} placeholder="0.00" autoFocus /></Field>
        </div>
        {vaccine && f.log && <Field label="Holds until" help={care.every_n ? 'Empty: until the next due date. Use the date in the passport when it differs.' : 'The date in the passport.'}><input type="date" value={f.valid_until} onChange={e => setF({ ...f, valid_until: e.target.value })} /></Field>}
        <ProSelect value={f.pro_id} onChange={id => setF({ ...f, pro_id: id })} />
        <Field label="Notes"><textarea rows={2} value={f.notes} onChange={e => setF({ ...f, notes: e.target.value })} placeholder="Batch number, product, how it went" /></Field>
        <label className="check-row"><input type="checkbox" checked={f.log} onChange={e => setF({ ...f, log: e.target.checked })} />Write it in the log</label>
        {f.log && (parseMoney(f.cost) || 0) > 0 && <MoneyTick checked={book} onChange={setBook} />}
        <Actions onClose={onClose} busy={busy} label="Mark done" />
      </form>
    </Modal>
  )
}

/** The usual care for the species (and, with AI, care for this pet) to add. */
export function SuggestModal({ pet, onClose }: { pet: Pet; onClose: () => void }) {
  const { toast } = useToast()
  const [list, setList] = useState<Suggestion[] | null>(null)
  const [picked, setPicked] = useState<Record<number, boolean>>({})
  const [ai, setAI] = useState<'' | 'asking' | 'done'>('')
  const [busy, setBusy] = useState(false)
  useEffect(() => { api.get<Suggestion[]>(`${V1}/templates?pet_id=${pet.id}`).then(l => { setList(l); setPicked(Object.fromEntries(l.map((_, i) => [i, true]))) }).catch(e => toast(errMsg(e), 'err')) }, [pet.id]) // eslint-disable-line react-hooks/exhaustive-deps
  const askAI = async () => {
    setAI('asking')
    try {
      const r = await api.post<{ ok: boolean; error?: string; suggestions?: Suggestion[] }>(`${V1}/pets/${pet.id}/suggest`)
      if (!r.ok) { toast(r.error || 'The AI did not answer', 'err'); setAI(''); return }
      const extra = (r.suggestions || []).filter(s => !(list || []).some(x => x.title.toLowerCase() === s.title.toLowerCase()))
      const base = list?.length || 0
      setList([...(list || []), ...extra]); setPicked(p => ({ ...p, ...Object.fromEntries(extra.map((_, i) => [base + i, true])) })); setAI('done')
    } catch (e) { toast(errMsg(e), 'err'); setAI('') }
  }
  const add = async () => {
    const care = (list || []).filter((_, i) => picked[i]).map(s => ({ pet_id: pet.id, kind: s.kind, title: s.title, every_n: s.every_n, every_unit: s.every_unit, soon_days: s.soon_days, notes: s.notes }))
    if (!care.length) return
    setBusy(true)
    try { await api.post(`${V1}/care/bulk`, { care }); toast(`${care.length} added, first due today — set the real dates from the passport`); announceChange(); onClose() } catch (e) { toast(errMsg(e), 'err') } finally { setBusy(false) }
  }
  const n = Object.values(picked).filter(Boolean).length
  return (
    <Modal title={`Care for ${pet.name}`} onClose={onClose} footer={<>
      <button type="button" className="btn ghost" onClick={askAI} disabled={ai !== ''}><Icon name="sparkles" size={15} />{ai === 'asking' ? 'Asking…' : ai === 'done' ? 'AI suggestions added' : `Ask AI about ${pet.name}`}</button>
      <span className="grow" /><button type="button" className="btn" onClick={onClose}>Cancel</button>
      <button type="button" className="btn primary" disabled={busy || n === 0} onClick={add}>Add {n || ''}</button></>}>
      {!list ? <Loading /> : (
        <div className="suggest-list">
          {list.map((s, i) => (
            <label key={i} className="suggest-row">
              <input type="checkbox" checked={!!picked[i]} onChange={e => setPicked({ ...picked, [i]: e.target.checked })} />
              <span className="grow"><b>{s.title}</b> <span className="muted small">· {repeatText(s.every_n, s.every_unit)}</span>{s.notes && <span className="muted small block-line">{s.notes}</span>}</span>
            </label>
          ))}
          <p className="muted small">General guidance; your vet's advice and the dates in the passport come first.</p>
        </div>
      )}
    </Modal>
  )
}

// ---------- pets ----------

export function PetModal({ pet, onClose, onSaved }: { pet?: Pet; onClose: () => void; onSaved?: (p: Pet) => void }) {
  const { settings } = useApp()
  const { pros } = useData()
  const { toast } = useToast()
  const [breeds, setBreeds] = useState<string[]>([])
  useEffect(() => { api.get<string[]>(`${V1}/breeds`).then(setBreeds).catch(() => {}) }, [])
  const [f, setF] = useState({ name: pet?.name || '', species: pet?.species || 'dog', breed: pet?.breed || '', sex: pet?.sex || '', neutered: !!pet?.neutered, born_on: pet?.born_on || '',
    color: pet?.color || '', microchip: pet?.microchip || '', passport_no: pet?.passport_no || '', food: pet?.food || '', allergies: pet?.allergies || '', conditions: pet?.conditions || '',
    insurer: pet?.insurer || '', policy_no: pet?.policy_no || '', insured_until: pet?.insured_until || '', vet_id: pet?.vet_id ?? (pros.filter(p => p.role === 'vet').length === 1 ? pros.find(p => p.role === 'vet')!.id : null),
    currency: pet?.currency || settings?.currency || 'EUR', money_tag: pet?.money_tag || '', notes: pet?.notes || '', passed_on: pet?.passed_on || '', archived: !!pet?.archived,
    share: pet?.share || '' })
  const [busy, setBusy] = useState(false)
  const save = async (e: React.FormEvent) => {
    e.preventDefault(); setBusy(true)
    try {
      const p = pet ? await api.put<Pet>(`${V1}/pets/${pet.id}`, f) : await api.post<Pet>(`${V1}/pets`, f)
      toast(pet ? 'Saved' : `${p.name} added`); announceChange(); onSaved?.(p); onClose()
    } catch (err) { toast(errMsg(err), 'err') } finally { setBusy(false) }
  }
  const vets = pros.filter(p => p.role === 'vet' || p.id === f.vet_id)
  return (
    <Modal title={pet ? `Edit ${pet.name}` : 'Add a pet'} onClose={onClose} size="lg">
      <form onSubmit={save} className="grid form-grid">
        <div className="two-col tight">
          <Field label="Name"><input value={f.name} onChange={e => setF({ ...f, name: e.target.value })} required maxLength={80} autoFocus placeholder="Luna" /></Field>
          <Field group label="Animal"><Select ariaLabel="Animal" value={f.species} onChange={v => setF({ ...f, species: v as Pet['species'] })} options={SPECIES.map(s => ({ value: s.value, label: s.label }))} /></Field>
        </div>
        <div className="three-col tight">
          <Field label="Breed"><input value={f.breed} onChange={e => setF({ ...f, breed: e.target.value })} list="ppt-breeds" maxLength={80} placeholder="Mixed" /><datalist id="ppt-breeds">{breeds.map(b => <option key={b} value={b} />)}</datalist></Field>
          <Field label="Born (a guess is fine)"><input type="date" value={f.born_on} max={todayISO()} onChange={e => setF({ ...f, born_on: e.target.value })} /></Field>
          <Field label="Colour and markings"><input value={f.color} onChange={e => setF({ ...f, color: e.target.value })} maxLength={80} /></Field>
        </div>
        <div className="two-col tight">
          <Field group label="Sex"><Segmented value={f.sex} onChange={v => setF({ ...f, sex: v as Pet['sex'] })} options={[{ value: 'female', label: 'Female' }, { value: 'male', label: 'Male' }, { value: '', label: 'Not sure' }]} /></Field>
          <label className="check-row self-end"><input type="checkbox" checked={f.neutered} onChange={e => setF({ ...f, neutered: e.target.checked })} />Neutered or spayed</label>
        </div>
        <div className="two-col tight">
          <Field label="Microchip"><input value={f.microchip} onChange={e => setF({ ...f, microchip: e.target.value })} inputMode="numeric" maxLength={40} placeholder="15 digits" /></Field>
          <Field label="Pet passport number"><input value={f.passport_no} onChange={e => setF({ ...f, passport_no: e.target.value })} maxLength={40} /></Field>
        </div>
        <Field group label="Vet"><Select ariaLabel="Vet" value={opt(f.vet_id)} onChange={v => setF({ ...f, vet_id: idOf(v) })} clearLabel="No vet yet" placeholder={vets.length ? 'Choose the vet' : 'Add a vet under Vets & sitters first'}
          options={vets.map(p => ({ value: String(p.id), label: p.name, hint: p.company }))} /></Field>
        <Field label="Food" help="What and how much, so a sitter knows."><input value={f.food} onChange={e => setF({ ...f, food: e.target.value })} placeholder="Dry food, 2 × 140 g a day" /></Field>
        <div className="two-col tight">
          <Field label="Allergies"><input value={f.allergies} onChange={e => setF({ ...f, allergies: e.target.value })} placeholder="Chicken, penicillin" /></Field>
          <Field label="Ongoing health matters"><input value={f.conditions} onChange={e => setF({ ...f, conditions: e.target.value })} placeholder="Kidney diet, arthritis" /></Field>
        </div>
        <div className="three-col tight">
          <Field label="Insurance"><input value={f.insurer} onChange={e => setF({ ...f, insurer: e.target.value })} placeholder="Insurer" /></Field>
          <Field label="Policy number"><input value={f.policy_no} onChange={e => setF({ ...f, policy_no: e.target.value })} maxLength={60} /></Field>
          <Field label="Insured until"><input type="date" value={f.insured_until} onChange={e => setF({ ...f, insured_until: e.target.value })} /></Field>
        </div>
        <Field label="Notes"><textarea rows={3} value={f.notes} onChange={e => setF({ ...f, notes: e.target.value })} placeholder="Afraid of fireworks, the key to the garden gate, how she likes her walks" /></Field>
        <ShareSelect value={f.share} onChange={share => setF({ ...f, share })} />
        {f.share && <p className="muted small">They can see {f.name || 'the pet'}, mark care done, log and weigh. Changing {f.name || 'the pet'} and the care plan stays with you.</p>}
        <div className="two-col tight">
          <Field label="Currency"><input value={f.currency} onChange={e => setF({ ...f, currency: e.target.value.toUpperCase() })} maxLength={3} required /></Field>
          {settings && settings.money_mode !== 'off' && <Field label="Tag on Pocket Money bookings (optional)"><input value={f.money_tag} onChange={e => setF({ ...f, money_tag: e.target.value })} placeholder={f.name.toLowerCase() || 'luna'} maxLength={40} /></Field>}
        </div>
        {pet && <div className="two-col tight">
          <Field label="Passed away on" help="Reminders stop; everything about them stays."><input type="date" value={f.passed_on} max={todayISO()} onChange={e => setF({ ...f, passed_on: e.target.value })} /></Field>
          <label className="check-row self-end"><input type="checkbox" checked={f.archived} onChange={e => setF({ ...f, archived: e.target.checked })} />Archived (rehomed or no longer with you)</label>
        </div>}
        <Actions onClose={onClose} busy={busy} label={pet ? 'Save' : 'Add pet'} />
      </form>
    </Modal>
  )
}

export function WeightModal({ pet, weight, onClose, onSaved }: { pet: Pick<Pet, 'id' | 'name' | 'weight'>; weight?: Weight; onClose: () => void; onSaved?: () => void }) {
  const { settings } = useApp()
  const { toast } = useToast()
  const unit = settings?.weight_unit || 'kg'
  const shown = (kg: number) => String(Math.round((unit === 'lb' ? kg * 2.20462 : kg) * 100) / 100)
  const [f, setF] = useState({ weighed_on: weight?.weighed_on || todayISO(), value: weight ? shown(weight.kg) : '', note: weight?.note || '' })
  const [busy, setBusy] = useState(false)
  const [sure, setSure] = useState(false)
  const remove = async () => {
    if (!weight) return
    if (!sure) { setSure(true); return }
    try { await api.del(`${V1}/weights/${weight.id}`); toast('Weight deleted'); announceChange(); onSaved?.(); onClose() } catch (err) { toast(errMsg(err), 'err') }
  }
  const save = async (e: React.FormEvent) => {
    e.preventDefault()
    const kg = parseWeight(f.value, unit)
    if (kg == null) { toast(`The weight is a number in ${unit}`, 'err'); return }
    setBusy(true)
    try {
      const body = { weighed_on: f.weighed_on, kg, note: f.note }
      if (weight) await api.put(`${V1}/weights/${weight.id}`, body)
      else await api.post(`${V1}/pets/${pet.id}/weights`, body)
      toast('Weight saved'); announceChange(); onSaved?.(); onClose()
    } catch (err) { toast(errMsg(err), 'err') } finally { setBusy(false) }
  }
  return (
    <Modal title={`${pet.name}: ${weight ? 'edit weight' : 'weigh'}`} onClose={onClose} size="sm">
      <form onSubmit={save} className="grid form-grid">
        {pet.weight && !weight && <p className="muted small">Last: {weightText(pet.weight.kg, unit)} on {pet.weight.weighed_on}</p>}
        <div className="two-col tight">
          <Field label={`Weight (${unit})`}><input inputMode="decimal" value={f.value} onChange={e => setF({ ...f, value: e.target.value })} required autoFocus /></Field>
          <Field label="Date"><input type="date" value={f.weighed_on} max={todayISO()} onChange={e => setF({ ...f, weighed_on: e.target.value })} required /></Field>
        </div>
        <Field label="Note"><input value={f.note} onChange={e => setF({ ...f, note: e.target.value })} placeholder="At the vet, after the diet change…" /></Field>
        <Actions onClose={onClose} busy={busy} label="Save weight" danger={weight && <button type="button" className="btn ghost danger-text" onClick={remove}><Icon name="trash" size={14} />{sure ? 'Delete it' : 'Delete'}</button>} />
      </form>
    </Modal>
  )
}

// ---------- pickers over the other apps ----------

export function PickerModal<T extends { id: number }>({ title, url, initial = '', onClose, onPick, row, needQuery }: { title: string; url: string; initial?: string; onClose: () => void; onPick: (t: T) => void; row: (t: T) => React.ReactNode; needQuery?: boolean }) {
  const [q, setQ] = useState(initial)
  const dq = useDebounce(q, 300)
  const [res, setRes] = useState<Picked<T> | null>(null)
  useEffect(() => {
    if (needQuery && !dq.trim()) { setRes({ connected: true, items: [] }); return }
    let live = true
    api.get<Picked<T>>(`${url}?q=${encodeURIComponent(dq)}`).then(r => { if (live) setRes(r) }).catch(e => live && setRes({ connected: false, detail: errMsg(e), items: [] }))
    return () => { live = false }
  }, [dq, url, needQuery])
  return (
    <Modal title={title} onClose={onClose} size="sm">
      <div className="grid" style={{ gap: 10 }}>
        <input value={q} onChange={e => setQ(e.target.value)} placeholder="Search…" autoFocus />
        <div className="pick-list">
          {!res ? <Loading /> : !res.connected || res.detail ? <p className="bad small">{res.detail}</p>
            : res.items.length === 0 ? <p className="muted small">{needQuery && !dq.trim() ? 'Type a name.' : 'Nothing found.'}</p>
            : res.items.map(it => <button key={it.id} type="button" className="pick-row" onClick={() => onPick(it)}>{row(it)}</button>)}
        </div>
      </div>
    </Modal>
  )
}

// ---------- attachments ----------

export function AttachModal({ owner, id, title, onClose, onSaved }: { owner: Attachment['owner_kind']; id: number; title: string; onClose: () => void; onSaved: () => void }) {
  const { settings } = useApp()
  const { toast } = useToast()
  const docsOn = !!settings && settings.documents_mode !== 'off'
  const [kind, setKind] = useState<'document' | 'url'>(docsOn ? 'document' : 'url')
  const [f, setF] = useState({ title: '', url: '' })
  const add = async (body: Record<string, unknown>) => {
    try { await api.post(`${V1}/attachments`, { owner_kind: owner, owner_id: id, ...body }); toast('Kept with ' + title); onSaved(); onClose() } catch (e) { toast(errMsg(e), 'err') }
  }
  return (
    <Modal title={`Keep a paper with ${title}`} onClose={onClose} size="sm">
      <div className="grid form-grid">
        <Segmented value={kind} onChange={setKind} options={[{ value: 'document', label: 'From Pocket Documents', disabled: !docsOn, title: docsOn ? '' : 'Pocket Documents is switched off in Settings → Connected apps' }, { value: 'url', label: 'A web link' }]} />
        {kind === 'document' ? (
          <DocPicker onPick={d => add({ kind: 'document', ref: String(d.id), title: d.title || d.original_name })} />
        ) : (
          <form onSubmit={e => { e.preventDefault(); add({ kind: 'url', url: f.url, title: f.title }) }} className="grid form-grid">
            <Field label="Link"><input value={f.url} onChange={e => setF({ ...f, url: e.target.value })} placeholder="https://…" required autoFocus /></Field>
            <Field label="Title"><input value={f.title} onChange={e => setF({ ...f, title: e.target.value })} placeholder="Lab results" /></Field>
            <Actions onClose={onClose} busy={false} label="Keep it" />
          </form>
        )}
      </div>
    </Modal>
  )
}

function DocPicker({ onPick }: { onPick: (d: DocumentItem) => void }) {
  const [q, setQ] = useState('')
  const dq = useDebounce(q, 300)
  const [res, setRes] = useState<Picked<DocumentItem> | null>(null)
  useEffect(() => {
    let live = true
    api.get<Picked<DocumentItem>>(`${V1}/links/documents?q=${encodeURIComponent(dq)}`).then(r => { if (live) setRes(r) }).catch(e => live && setRes({ connected: false, detail: errMsg(e), items: [] }))
    return () => { live = false }
  }, [dq])
  return (
    <div className="grid" style={{ gap: 10 }}>
      <input value={q} onChange={e => setQ(e.target.value)} placeholder="Search your documents (passport, invoice, lab results…)" autoFocus />
      <div className="pick-list">
        {!res ? <Loading /> : res.detail ? <p className="bad small">{res.detail}</p> : res.items.length === 0 ? <p className="muted small">Nothing found.</p>
          : res.items.map(d => <button key={d.id} type="button" className="pick-row" onClick={() => onPick(d)}><Icon name="file" size={15} /><span className="grow"><b>{d.title || d.original_name}</b><span className="muted small block-line">{[d.document_type_name, d.correspondent_name, (d.created || d.added_at || '').slice(0, 10)].filter(Boolean).join(' · ')}</span></span></button>)}
      </div>
    </div>
  )
}

// ---------- vets, groomers, sitters ----------

export function ProModal({ pro, onClose, onSaved }: { pro?: Pro; onClose: () => void; onSaved?: (p: Pro) => void }) {
  const { settings } = useApp()
  const { toast } = useToast()
  const [f, setF] = useState({ name: pro?.name || '', role: pro?.role || 'vet', company: pro?.company || '', phone: pro?.phone || '', email: pro?.email || '', website: pro?.website || '',
    address: pro?.address || '', notes: pro?.notes || '', rating: pro?.rating || 0, emergency: !!pro?.emergency })
  const [busy, setBusy] = useState(false)
  const [pick, setPick] = useState(false)
  const save = async (e: React.FormEvent) => {
    e.preventDefault(); setBusy(true)
    try {
      const p = pro ? await api.put<Pro>(`${V1}/pros/${pro.id}`, f) : await api.post<Pro>(`${V1}/pros`, f)
      toast(pro ? 'Saved' : `${p.name} added`); announceChange(); onSaved?.(p); onClose()
    } catch (err) { toast(errMsg(err), 'err') } finally { setBusy(false) }
  }
  const fromContact = async (c: ContactItem) => {
    try { const p = await api.post<Pro>(`${V1}/pros/from-contact`, { contact_id: c.id, role: f.role }); toast(`${p.name} added from your contacts`); announceChange(); onSaved?.(p); onClose() } catch (e) { toast(errMsg(e), 'err') }
  }
  const contactsOn = !!settings && settings.contacts_mode !== 'off'
  return (
    <Modal title={pro ? `Edit ${pro.name}` : 'Add a vet, groomer or sitter'} onClose={onClose}>
      <form onSubmit={save} className="grid form-grid">
        <Field group label="Who they are"><Select ariaLabel="Role" value={f.role} onChange={v => setF({ ...f, role: v })} options={PRO_ROLES.map(r => ({ value: r.value, label: r.label }))} /></Field>
        {!pro && contactsOn && <button type="button" className="btn" onClick={() => setPick(true)} disabled={settings?.contacts_via === ''} title={settings?.contacts_via === '' ? settings?.contacts_detail : ''}><Icon name="users" size={15} />Pick from Pocket Contacts</button>}
        <div className="two-col tight">
          <Field label="Name"><input value={f.name} onChange={e => setF({ ...f, name: e.target.value })} required maxLength={120} autoFocus={!!pro} /></Field>
          <Field label={f.role === 'vet' ? 'Clinic' : 'Company'}><input value={f.company} onChange={e => setF({ ...f, company: e.target.value })} /></Field>
        </div>
        <div className="two-col tight">
          <Field label="Phone"><input type="tel" value={f.phone} onChange={e => setF({ ...f, phone: e.target.value })} /></Field>
          <Field label="Email"><input type="email" value={f.email} onChange={e => setF({ ...f, email: e.target.value })} /></Field>
        </div>
        <div className="two-col tight">
          <Field label="Address"><input value={f.address} onChange={e => setF({ ...f, address: e.target.value })} /></Field>
          <Field label="Website"><input value={f.website} onChange={e => setF({ ...f, website: e.target.value })} placeholder="https://…" /></Field>
        </div>
        {f.role === 'vet' && <label className="check-row"><input type="checkbox" checked={f.emergency} onChange={e => setF({ ...f, emergency: e.target.checked })} />Open around the clock for emergencies</label>}
        <Field group label="How happy you are"><Stars value={f.rating} onChange={v => setF({ ...f, rating: v })} /></Field>
        <Field label="Notes"><textarea rows={2} value={f.notes} onChange={e => setF({ ...f, notes: e.target.value })} placeholder="Book online, has a key, Saturdays too…" /></Field>
        <Actions onClose={onClose} busy={busy} label={pro ? 'Save' : 'Add'} />
      </form>
      {pick && <PickerModal<ContactItem> title="Pick from Pocket Contacts" url={`${V1}/links/contacts`} needQuery onClose={() => setPick(false)} onPick={fromContact}
        row={c => <><Icon name="user" size={15} /><span className="grow"><b>{c.fn || c.org}</b><span className="muted small block-line">{[c.org !== c.fn ? c.org : '', c.phones?.[0], c.emails?.[0]].filter(Boolean).join(' · ')}</span></span></>} />}
    </Modal>
  )
}

export function Stars({ value, onChange }: { value: number; onChange?: (v: number) => void }) {
  return (
    <span className="stars" role={onChange ? 'radiogroup' : undefined} aria-label={`${value} of 5`}>
      {[1, 2, 3, 4, 5].map(n => onChange
        ? <button key={n} type="button" className={n <= value ? 'on' : ''} aria-label={`${n} of 5`} onClick={() => onChange(n === value ? 0 : n)}><Icon name="star" size={18} /></button>
        : <Icon key={n} name="star" size={13} className={n <= value ? 'on' : ''} />)}
    </span>
  )
}

export { money }
