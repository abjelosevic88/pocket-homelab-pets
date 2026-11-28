// My pets; one pet's profile with its care, health log, vaccines, weight and papers.
import type React from 'react'
import { useState } from 'react'
import { Link, useNavigate, useParams } from 'react-router-dom'
import { api, V1 } from '../lib/api'
import { useApp } from '../lib/app-context'
import { announceChange, useData, useOnChange } from '../lib/data'
import { fmtDate } from '../lib/format'
import { SPECIES_NAME, ageText, livePets, money, weightText } from '../lib/pets'
import type { Attachment, Care, Pet, PetRecord, Suggestion, Vaccine, Weight } from '../lib/types'
import { Card, Confirm, Empty, Loading, Modal, errMsg, useAsync, useToast } from '../components/ui'
import { Icon } from '../components/icons'
import { AttachModal, CareModal, PetModal, RecordModal, SuggestModal, WeightModal } from '../components/Forms'
import { CareRow, PetBadge, PetRow, RecordRow, byText, useShareText } from '../components/Rows'
import { LinkedFrom } from '../pocket-ui/LinkedFrom'
import { WeightChart } from '../components/WeightChart'
import { openCreate, useCrumb } from '../components/Layout'

export default function Pets() {
  const { pets } = useData()
  const live = livePets(pets)
  const gone = (pets || []).filter(p => p.archived || p.passed_on)
  return (
    <div className="stack loose">
      <div className="pet-head">
        <div className="grow"><h1 className="pet-title">My pets</h1><p className="muted">Each with their microchip, passport, food, vet, insurance and health.</p></div>
        <button type="button" className="btn primary" onClick={() => openCreate('pet')}><Icon name="plus" size={15} />Add a pet</button>
      </div>
      {!pets ? <Loading /> : pets.length === 0 ? <Empty title="No pets yet" icon="paw">Add your dog, cat, rabbit or fish — anyone who needs looking after.</Empty> : <>
        {live.length > 0 && <Card flush><div className="list">{live.map(p => <PetRow key={p.id} p={p} />)}</div></Card>}
        {gone.length > 0 && <Card title={<>In memory and rehomed <span className="muted count">{gone.length}</span></>} flush><div className="list">{gone.map(p => <PetRow key={p.id} p={p} />)}</div></Card>}
      </>}
    </div>
  )
}

interface PetData { pet: Pet; care: Care[]; records: PetRecord[]; weights: Weight[]; vaccines: Vaccine[]; attachments: Attachment[]; insurance: '' | 'active' | 'ending' | 'ended'; suggestions: Suggestion[] }

export function PetPage() {
  const { id } = useParams()
  const navigate = useNavigate()
  const { settings } = useApp()
  const { toast } = useToast()
  const { data, reload, error } = useAsync(() => api.get<PetData>(`${V1}/pets/${id}`), [id])
  useOnChange(reload)
  const [modal, setModal] = useState<'' | 'edit' | 'care' | 'record' | 'suggest' | 'attach' | 'delete' | 'weigh' | 'sitter'>('')
  const [weight, setWeight] = useState<Weight | null>(null)
  const { user } = useApp()
  const shareText = useShareText(data?.pet)
  useCrumb(data?.pet.name)
  if (error) return <div className="callout danger"><Icon name="alert" size={15} />{error}</div>
  if (!data) return <Loading />
  const p = data.pet
  const unit = settings?.weight_unit || 'kg'
  const open = data.care.filter(j => j.status !== 'done')
  const gone = !!p.passed_on || p.archived
  const mine = p.mine // someone the pet is shared with looks after it; changing it stays with the owner
  const shared = !mine || !!p.share
  const canEdit = (x: { by_user_id: number | null }) => mine || (!!user && x.by_user_id === user.id)
  const detach = async (a: Attachment) => { try { await api.del(`${V1}/attachments/${a.id}`); reload() } catch (e) { toast(errMsg(e), 'err') } }
  const age = ageText(p)
  const rows: [string, React.ReactNode][] = [
    ['Animal', [SPECIES_NAME[p.species] || p.species, p.breed].filter(Boolean).join(' · ')],
    ['Born', p.born_on && `${fmtDate(p.born_on)}${age ? ` · ${age}${p.passed_on ? '' : ' old'}` : ''}`],
    ['Sex', [p.sex === 'female' ? 'Female' : p.sex === 'male' ? 'Male' : '', p.neutered ? (p.sex === 'female' ? 'spayed' : 'neutered') : ''].filter(Boolean).join(', ')],
    ['Colour', p.color],
    ['Microchip', p.microchip && <code key="m">{p.microchip}</code>],
    ['Passport', p.passport_no && <code key="p">{p.passport_no}</code>],
    ['Vet', p.vet_id ? <span key="v"><Link to={`/pros/${p.vet_id}`}>{p.vet_name}</Link>{p.vet_phone && <> · <a href={`tel:${p.vet_phone.replace(/\s/g, '')}`}>{p.vet_phone}</a></>}</span> : ''],
    ['Food', p.food],
    ['Allergies', p.allergies && <span key="a" className="warn-text">{p.allergies}</span>],
    ['Health', p.conditions],
    ['Insurance', (p.insurer || p.insured_until) && <span key="i" className={data.insurance === 'ended' ? 'muted' : data.insurance === 'ending' ? 'warn-text' : ''}>{[p.insurer, p.policy_no].filter(Boolean).join(' · ')}{p.insured_until ? ` · ${data.insurance === 'ended' ? 'ended' : 'until'} ${fmtDate(p.insured_until)}` : ''}</span>],
    ['Spent this year', p.spent_year ? money(p.spent_year, p.currency) : ''],
    ['Passed away', p.passed_on && fmtDate(p.passed_on)],
  ]
  return (
    <div className="stack loose">
      <div className="detail-head">
        <PetBadge pet={p} size={52} />
        <div className="grow">
          <h1 className="pet-title">{p.name}{p.passed_on ? <span className="badge">in memory</span> : p.archived ? <span className="badge">archived</span> : null}</h1>
          <p className="muted">{[p.breed || SPECIES_NAME[p.species], age, p.weight && weightText(p.weight.kg, unit)].filter(Boolean).join(' · ')}</p>
          {shareText && <p className="muted small share-line"><Icon name="users" size={13} />{shareText}</p>}
        </div>
      </div>
      <div className="row wrap toolbar">
        <button type="button" className="btn primary" onClick={() => setModal('record')}><Icon name="note" size={15} />Add to the log</button>
        {!gone && <button type="button" className="btn" onClick={() => setModal('weigh')}><Icon name="scale" size={15} />Weigh</button>}
        {!gone && mine && <button type="button" className="btn" onClick={() => setModal('suggest')}><Icon name="sparkles" size={15} />Usual care</button>}
        {!gone && <button type="button" className="btn" onClick={() => setModal('sitter')}><Icon name="file" size={15} />For the sitter</button>}
        <span className="grow" />
        {mine && <button type="button" className="btn ghost" onClick={() => setModal('edit')}><Icon name="edit" size={15} />Edit</button>}
        {mine && <button type="button" className="btn ghost danger-text" onClick={() => setModal('delete')}><Icon name="trash" size={15} />Delete</button>}
      </div>
      {data.insurance === 'ending' && !gone && <div className="callout warn"><Icon name="shield" size={15} /><div>The insurance{p.insurer ? ` with ${p.insurer}` : ''} ends on {fmtDate(p.insured_until)}. Renew it before then to stay covered.</div></div>}
      <div className="pet-grid profile">
        <div className="stack">
          <Card title="Care" flush actions={!gone && mine && <button type="button" className="btn ghost sm" onClick={() => setModal('care')}><Icon name="plus" size={14} />Add</button>}>
            {open.length === 0 ? (
              <div className="pad stack">
                <p className="muted">{gone ? 'No care planned.' : 'No care planned yet.'}</p>
                {!gone && mine && data.suggestions.length > 0 && <div className="row wrap"><button type="button" className="btn sm" onClick={() => setModal('suggest')}><Icon name="sparkles" size={14} />See the usual care for a {(SPECIES_NAME[p.species] || 'pet').toLowerCase()}</button><span className="muted small">e.g. {data.suggestions[0].title.toLowerCase()}</span></div>}
              </div>
            ) : <div className="list">{open.map(j => <CareRow key={j.id} care={j} showPet={false} onChanged={reload} />)}</div>}
          </Card>
          <Card title="Health log" sub={data.records.length ? `${data.records.length} entries` : undefined} flush>
            {data.records.length === 0 ? <p className="muted pad">Nothing logged yet.</p> : <div className="list">{data.records.slice(0, 30).map(r => <RecordRow key={r.id} r={r} showPet={false} showBy={shared} />)}</div>}
            {data.records.length > 30 && <div className="pad"><Link to="/log" className="btn sm">All entries in the log</Link></div>}
          </Card>
        </div>
        <div className="stack">
          <Card title="Details">
            <dl className="set-dl">{rows.filter(([, v]) => v).map(([k, v]) => <div key={k}><dt>{k}</dt><dd>{v}</dd></div>)}</dl>
            {p.notes && <p className="notes">{p.notes}</p>}
            <LinkedFrom kind="pet" id={p.id} />
          </Card>
          {data.vaccines.length > 0 && <Card title="Vaccines" sub="The latest of each" flush>
            <div className="list">{data.vaccines.map(v => (
              <Link key={v.record_id} to={`/log/${v.record_id}`} className="list-row">
                <span className="list-ico"><Icon name="syringe" size={16} /></span>
                <span className="grow row-main"><span className="row-title">{v.title}</span><span className="muted small">Given {fmtDate(v.date)}{v.valid_until ? ` · holds until ${fmtDate(v.valid_until)}` : ''}</span></span>
                {v.state && <span className={`pill ${v.state === 'ended' ? 'st-overdue' : v.state === 'ending' ? 'st-soon' : 'st-ok'}`}>{v.state === 'ended' ? 'Ran out' : v.state === 'ending' ? `${v.days_left} days left` : 'Valid'}</span>}
              </Link>))}</div>
          </Card>}
          <Card title="Weight" sub={p.weight ? `${weightText(p.weight.kg, unit)} on ${fmtDate(p.weight.weighed_on)}` : undefined} flush actions={!gone && <button type="button" className="btn ghost sm" onClick={() => setModal('weigh')}><Icon name="plus" size={14} />Weigh</button>}>
            {data.weights.length === 0 ? <p className="muted pad">Weigh {p.name} now and then: a slow change is easy to miss and often the first sign of trouble.</p> : <>
              {data.weights.length > 1 && <div className="pad-x"><WeightChart weights={data.weights} unit={unit} /></div>}
              <div className="list">{data.weights.slice(0, 6).map(w => {
                const inner = <>
                  <span className="list-ico"><Icon name="scale" size={16} /></span>
                  <span className="grow row-main"><span className="row-title">{weightText(w.kg, unit)}</span><span className="muted small">{[fmtDate(w.weighed_on), w.note, shared && byText(w)].filter(Boolean).join(' · ')}</span></span>
                  {w.change != null && w.change !== 0 && <span className="muted small tnum">{weightText(w.change, unit, true)}</span>}
                </>
                return canEdit(w) ? <button key={w.id} type="button" className="list-row" onClick={() => setWeight(w)}>{inner}</button> : <div key={w.id} className="list-row">{inner}</div>
              })}</div>
            </>}
          </Card>
          <Card title="Papers and links" sub="Pet passport, lab results, invoices" flush actions={mine && <button type="button" className="btn ghost sm" onClick={() => setModal('attach')}><Icon name="plus" size={14} />Add</button>}>
            {data.attachments.length === 0 ? <p className="muted pad">{settings?.documents_mode !== 'off' ? 'Keep the pet passport scan or lab results from Pocket Documents, or a web link.' : 'Keep a web link to the passport scan or lab results.'}</p>
              : <div className="list">{data.attachments.map(a => (
                <div key={a.id} className="list-row">
                  <span className="list-ico"><Icon name={a.kind === 'document' ? 'file' : 'link'} size={16} /></span>
                  <span className="grow row-main">{a.open_url ? <a href={a.open_url} target="_blank" rel="noreferrer" className="row-title">{a.title}</a> : <span className="row-title">{a.title}</span>}
                    <span className="muted small">{a.kind === 'document' ? 'Pocket Documents' : (a.url.replace(/^https?:\/\//, '').split('/')[0])}</span></span>
                  {mine && <button type="button" className="btn ghost sm icon-only" onClick={() => detach(a)} aria-label={`Remove ${a.title}`} title="Remove"><Icon name="x" size={14} /></button>}
                </div>))}</div>}
          </Card>
        </div>
      </div>
      {modal === 'edit' && <PetModal pet={p} onClose={() => setModal('')} onSaved={reload} />}
      {modal === 'care' && <CareModal preset={{ pet_id: p.id }} onClose={() => setModal('')} onSaved={reload} />}
      {modal === 'record' && <RecordModal preset={{ pet_id: p.id }} onClose={() => setModal('')} onSaved={reload} />}
      {modal === 'suggest' && <SuggestModal pet={p} onClose={() => { setModal(''); reload() }} />}
      {modal === 'attach' && <AttachModal owner="pet" id={p.id} title={p.name} onClose={() => setModal('')} onSaved={reload} />}
      {modal === 'weigh' && <WeightModal pet={p} onClose={() => setModal('')} onSaved={reload} />}
      {weight && <WeightModal pet={p} weight={weight} onClose={() => setWeight(null)} onSaved={reload} />}
      {modal === 'sitter' && <SitterSheet pet={p} care={open} onClose={() => setModal('')} />}
      {modal === 'delete' && <Confirm title={`Delete ${p.name}?`} message={<>Everything about {p.name} goes: care, the health log, weights and papers. To keep the memories instead, set <b>Passed away on</b> or <b>Archived</b> under Edit.</>} confirmLabel="Delete"
        onCancel={() => setModal('')} onConfirm={async () => { setModal(''); try { await api.del(`${V1}/pets/${p.id}`); toast('Deleted'); announceChange(); navigate('/pets') } catch (e) { toast(errMsg(e), 'err') } }} />}
    </div>
  )
}

/** Everything a sitter needs on one page: food, medicine, the vet, what to watch. */
function SitterSheet({ pet: p, care, onClose }: { pet: Pet; care: Care[]; onClose: () => void }) {
  const { toast } = useToast()
  const { pros } = useData()
  const emergency = pros.find(x => x.emergency)
  const daily = care.filter(c => c.every_n > 0 && (c.every_unit === 'day' || c.every_unit === 'week'))
  const soon = care.filter(c => c.days_left <= 21 && !daily.includes(c))
  const lines = [
    `${p.name} — ${[SPECIES_NAME[p.species], p.breed, ageText(p, true)].filter(Boolean).join(', ')}`,
    p.food && `Food: ${p.food}`,
    ...daily.map(c => `${c.title}: ${c.every_n === 1 ? (c.every_unit === 'day' ? 'every day' : 'every week') : `every ${c.every_n} ${c.every_unit}s`}${c.notes ? ` (${c.notes})` : ''}`),
    ...soon.map(c => `Due ${fmtDate(c.due_on, false)}: ${c.title}`),
    p.allergies && `Allergies: ${p.allergies}`,
    p.conditions && `Health: ${p.conditions}`,
    p.vet_name && `Vet: ${p.vet_name}${p.vet_phone ? `, ${p.vet_phone}` : ''}`,
    emergency && `Emergency vet (24/7): ${emergency.name}${emergency.phone ? `, ${emergency.phone}` : ''}${emergency.address ? `, ${emergency.address}` : ''}`,
    p.microchip && `Microchip: ${p.microchip}`,
    p.notes,
  ].filter(Boolean) as string[]
  const copy = async () => { try { await navigator.clipboard.writeText(lines.join('\n')); toast('Copied') } catch { toast('Copy did not work here', 'err') } }
  return (
    <Modal title={`For the sitter: ${p.name}`} onClose={onClose} footer={<><span className="grow" /><button type="button" className="btn" onClick={() => window.print()}><Icon name="file" size={15} />Print</button><button type="button" className="btn primary" onClick={copy}><Icon name="copy" size={15} />Copy</button></>}>
      <div className="sitter-sheet">{lines.map((l, i) => <p key={i} className={i === 0 ? 'sitter-first' : ''}>{l}</p>)}</div>
    </Modal>
  )
}
