// Care: everything that comes back (or is planned once), grouped by how urgent it is; one piece of care with its history.
import { useState } from 'react'
import { Link, useNavigate, useParams } from 'react-router-dom'
import { api, V1 } from '../lib/api'
import { useApp } from '../lib/app-context'
import { announceChange, useData, useOnChange } from '../lib/data'
import { fmtDate } from '../lib/format'
import { CARE_KINDS, CARE_KIND_ICON, CARE_KIND_NAME, STATUS_NAME, livePets, money, repeatText, usePetFilter } from '../lib/pets'
import type { Care as CareT, CareStatus, PetRecord } from '../lib/types'
import { Card, Confirm, Empty, Loading, Menu, type Anchor, errMsg, rectOf, useAsync, useToast } from '../components/ui'
import { Icon } from '../components/icons'
import { CareModal, DoneModal } from '../components/Forms'
import { Select } from '../components/Select'
import { CareRow, RecordRow, StatusPill } from '../components/Rows'
import { openCreate, useCrumb } from '../components/Layout'
import { PetPicker } from './Overview'

const ORDER: CareStatus[] = ['overdue', 'due', 'soon', 'ok', 'paused', 'done']

export default function Care() {
  const { pets } = useData()
  const [pet, setPet] = usePetFilter(pets)
  const [q, setQ] = useState('')
  const [kind, setKind] = useState('')
  const [all, setAll] = useState(false)
  const { data, reload, error } = useAsync(() => api.get<CareT[]>(`${V1}/care?${new URLSearchParams({ pet_id: String(pet), q, kind, all: all ? '1' : '' })}`), [pet, q, kind, all])
  useOnChange(reload)
  const many = livePets(pets).length > 1
  return (
    <div className="stack loose">
      <div className="pet-head">
        <div className="grow"><h1 className="pet-title">Care</h1><p className="muted">Vaccines, worming, flea and tick, nails, medicine: what comes back, and what is planned once. Mark it done and the next date is set for you.</p></div>
        <PetPicker value={pet} onChange={setPet} />
        <button type="button" className="btn primary" onClick={() => openCreate('care')}><Icon name="plus" size={15} />Add care</button>
      </div>
      <div className="row wrap filters">
        <input className="search-in" value={q} onChange={e => setQ(e.target.value)} placeholder="Find care…" aria-label="Find care" />
        <Select ariaLabel="Kind" value={kind} onChange={setKind} clearLabel="Every kind" placeholder="Every kind" options={CARE_KINDS.map(k => ({ value: k.value, label: k.label }))} />
        <label className="check-row"><input type="checkbox" checked={all} onChange={e => setAll(e.target.checked)} />Show finished one-offs</label>
      </div>
      {error && <div className="callout danger"><Icon name="alert" size={15} />{error}</div>}
      {!data ? <Loading /> : data.length === 0 ? (
        <Empty title={q || kind ? 'Nothing matches' : 'No care yet'} icon="syringe">{!q && !kind && <>Open a pet and pick from the usual care for its species, or <button type="button" className="link-btn" onClick={() => openCreate('care')}>add care yourself</button>.</>}</Empty>
      ) : ORDER.map(st => {
        const list = data.filter(j => j.status === st)
        if (!list.length) return null
        return (
          <Card key={st} title={<>{STATUS_NAME[st]} <span className="muted count">{list.length}</span></>} flush>
            <div className="list">{list.map(j => <CareRow key={j.id} care={j} showPet={many && !pet} onChanged={reload} />)}</div>
          </Card>
        )
      })}
    </div>
  )
}

interface CareData { care: CareT; records: PetRecord[]; task_url: string; calendar_url: string }

export function CarePage() {
  const { id } = useParams()
  const navigate = useNavigate()
  const { settings } = useApp()
  const { toast } = useToast()
  const { data, reload, error } = useAsync(() => api.get<CareData>(`${V1}/care/${id}`), [id])
  useOnChange(reload)
  const [edit, setEdit] = useState(false)
  const [done, setDone] = useState(false)
  const [del, setDel] = useState(false)
  const [snooze, setSnooze] = useState<Anchor | null>(null)
  useCrumb(data?.care.title)
  if (error) return <div className="callout danger"><Icon name="alert" size={15} />{error}</div>
  if (!data) return <Loading />
  const j = data.care
  const act = async (fn: () => Promise<unknown>, msg: string) => { try { await fn(); toast(msg); announceChange(); reload() } catch (e) { toast(errMsg(e), 'err') } }
  const tasksOn = settings && settings.tasks_mode !== 'off'
  const tasksReady = settings?.tasks_via !== ''
  const spent = data.records.reduce((s, r) => s + r.cost, 0)
  return (
    <div className="stack loose">
      <div className="detail-head">
        <span className={`detail-ico st-${j.status}`}><Icon name={CARE_KIND_ICON[j.kind] || 'check-square'} size={22} /></span>
        <div className="grow">
          <h1 className="pet-title">{j.title}</h1>
          <p className="muted">{[<Link key="p" to={`/pets/${j.pet_id}`}>{j.pet_name}</Link>, CARE_KIND_NAME[j.kind], repeatText(j.every_n, j.every_unit)].filter(Boolean).reduce<React.ReactNode[]>((a, x, i) => i ? [...a, ' · ', x] : [x], [])}</p>
        </div>
        <StatusPill care={j} />
      </div>
      <div className="row wrap toolbar">
        {j.status !== 'done' && <button type="button" className="btn primary" onClick={() => setDone(true)}><Icon name="check" size={15} />Mark done</button>}
        {j.status !== 'done' && j.mine && <button type="button" className="btn" onClick={e => setSnooze(rectOf(e.currentTarget))}><Icon name="clock" size={15} />Later</button>}
        {j.every_n > 0 && j.status !== 'done' && j.mine && <button type="button" className="btn" onClick={() => act(() => api.post(`${V1}/care/${j.id}/skip`), 'Skipped this time')}><Icon name="repeat" size={15} />Skip this time</button>}
        {tasksOn && j.status !== 'done' && j.mine && (data.task_url ? <a className="btn" href={data.task_url} target="_blank" rel="noreferrer"><Icon name="check-square" size={15} />In Pocket Tasks</a>
          : <button type="button" className="btn" disabled={!tasksReady} title={tasksReady ? 'Add it to your task list, with its due date' : settings?.tasks_detail}
            onClick={() => act(() => api.post(`${V1}/care/${j.id}/task`), 'Added to Pocket Tasks')}><Icon name="check-square" size={15} />Add to my tasks</button>)}
        <span className="grow" />
        {j.mine && <button type="button" className="btn ghost" onClick={() => setEdit(true)}><Icon name="edit" size={15} />Edit</button>}
        {j.mine && <button type="button" className="btn ghost danger-text" onClick={() => setDel(true)}><Icon name="trash" size={15} />Delete</button>}
      </div>
      {snooze && <Menu anchor={snooze} onClose={() => setSnooze(null)} items={[3, 7, 14, 30].map(d => ({ label: `${d} days later`, onSelect: () => act(() => api.post(`${V1}/care/${j.id}/snooze`, { days: d }), `Moved ${d} days`) }))} />}
      <div className="pet-grid">
        <Card title="Details">
          <dl className="set-dl">
            <div><dt>Due</dt><dd>{j.status === 'done' ? `Finished ${fmtDate(j.finished_at.slice(0, 10))}` : fmtDate(j.due_on)}</dd></div>
            <div><dt>How often</dt><dd>{repeatText(j.every_n, j.every_unit)}</dd></div>
            <div><dt>Reminder</dt><dd>{j.soon_days ? `${j.soon_days} days before` : 'On the day'}</dd></div>
            {j.last_done && <div><dt>Last done</dt><dd>{fmtDate(j.last_done)} · {j.done_count} {j.done_count === 1 ? 'time' : 'times'} in all</dd></div>}
            {j.pro_name && <div><dt>Who</dt><dd><Link to={`/pros/${j.pro_id}`}>{j.pro_name}</Link></dd></div>}
            {j.est_cost != null && <div><dt>Usual cost</dt><dd>{money(j.est_cost, j.currency)}</dd></div>}
            {settings?.calendar_sync && j.mine && <div><dt>Calendar</dt><dd>{j.cal_event_id ? (data.calendar_url ? <a href={data.calendar_url} target="_blank" rel="noreferrer">On your calendar</a> : 'On your calendar') : j.paused || j.status === 'done' ? 'Not shown' : 'Added within minutes'}</dd></div>}
          </dl>
          {j.notes && <p className="notes">{j.notes}</p>}
        </Card>
        <Card title="History" sub={data.records.length ? `${data.records.length} times logged${spent ? ` · ${money(spent, j.currency)} in all` : ''}` : undefined} flush>
          {data.records.length === 0 ? <p className="muted pad">Nothing logged for it yet. Mark it done and it appears here.</p>
            : <div className="list">{data.records.map(r => <RecordRow key={r.id} r={r} showPet={false} />)}</div>}
        </Card>
      </div>
      {edit && <CareModal care={j} onClose={() => setEdit(false)} onSaved={reload} />}
      {done && <DoneModal care={j} onClose={() => setDone(false)} onDone={reload} />}
      {del && <Confirm title={`Delete “${j.title}”?`} message="The care and its reminders go; what was logged for it stays in the health log." confirmLabel="Delete"
        onCancel={() => setDel(false)} onConfirm={() => { setDel(false); act(() => api.del(`${V1}/care/${j.id}`), 'Deleted').then(() => navigate('/care')) }} />}
    </div>
  )
}
