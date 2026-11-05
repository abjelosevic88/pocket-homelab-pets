// Overview: what needs doing now, what is coming, what runs out, birthdays, trips, what was done lately and what it cost.
import { Link } from 'react-router-dom'
import { api, V1 } from '../lib/api'
import { useApp } from '../lib/app-context'
import { useData, useOnChange } from '../lib/data'
import { fmtDate } from '../lib/format'
import { livePets, money, usePetFilter } from '../lib/pets'
import type { Overview as OverviewT } from '../lib/types'
import { Card, Empty, Loading, useAsync } from '../components/ui'
import { Icon } from '../components/icons'
import { Select } from '../components/Select'
import { CareRow, PetBadge, RecordRow } from '../components/Rows'
import { openCreate } from '../components/Layout'

export function PetPicker({ value, onChange }: { value: number; onChange: (id: number) => void }) {
  const { pets } = useData()
  const live = livePets(pets)
  if (live.length < 2) return null
  return <div className="pet-pick"><Select ariaLabel="Pet" value={String(value)} onChange={v => onChange(Number(v))} options={[{ value: '0', label: 'All pets' }, ...live.map(p => ({ value: String(p.id), label: p.name }))]} /></div>
}

export default function Overview() {
  const { user } = useApp()
  const { pets } = useData()
  const [pet, setPet] = usePetFilter(pets)
  const { data: o, reload, error } = useAsync(() => api.get<OverviewT>(`${V1}/overview${pet ? `?pet_id=${pet}` : ''}`), [pet])
  useOnChange(reload)
  if (error) return <div className="callout danger"><Icon name="alert" size={15} />{error}</div>
  if (!o) return <Loading />
  const first = (user?.name || '').split(' ')[0]
  const live = livePets(o.pets)
  if (o.pets.length === 0) return (
    <Card className="welcome">
      <div className="welcome-body">
        <img src="/favicon.svg" alt="" width={56} height={56} />
        <div className="grow">
          <h2>Welcome to Pocket Pets</h2>
          <p className="muted">Add your pet with its microchip, food and vet. Pocket Pets suggests the usual care — vaccines, worming, flea and tick — reminds you before it is due, and keeps a health log of vet visits and what they cost.</p>
          <div className="row wrap mt"><button type="button" className="btn primary" onClick={() => openCreate('pet')}><Icon name="plus" size={15} />Add your pet</button></div>
        </div>
      </div>
    </Card>
  )
  const n = o.counts.overdue + o.counts.due
  const cur = o.spent_year[0]?.currency || o.pets[0]?.currency || 'EUR'
  const spent = o.spent_year.filter(r => r.currency === cur).reduce((s, r) => s + r.total, 0)
  const before = o.spent_last_year_to_date.filter(r => r.currency === cur).reduce((s, r) => s + r.total, 0)
  const many = live.length > 1 && !pet
  return (
    <div className="stack loose">
      <div className="pet-head">
        <div className="grow">
          <h1 className="pet-title">{first && first !== 'Admin' ? `Hello, ${first}` : 'Your pets'}</h1>
          <p className="muted">{n > 0 ? `${n} ${n === 1 ? 'thing needs' : 'things need'} doing${o.counts.soon ? `, ${o.counts.soon} more soon` : ''}.` : o.counts.soon ? `Nothing due today; ${o.counts.soon} coming up soon.` : 'Nothing needs doing right now.'}</p>
        </div>
        <PetPicker value={pet} onChange={setPet} />
      </div>

      {!pet && live.length > 0 && <div className="pet-strip">{live.map(p => (
        <Link key={p.id} to={`/pets/${p.id}`} className="pet-chip">
          <PetBadge pet={p} size={36} />
          <span className="grow"><b>{p.name}</b><span className="muted small block-line">{p.overdue ? `${p.overdue} overdue` : p.due_soon ? `${p.due_soon} due soon` : 'All good'}</span></span>
        </Link>))}</div>}

      {o.away.map(t => (
        <div key={t.trip_id} className="callout info away">
          <Icon name="plane" size={15} />
          <div className="grow"><b>{t.name || t.destination}</b> — {t.days_until > 0 ? `${fmtDate(t.start)} to ${fmtDate(t.end)}` : `until ${fmtDate(t.end)}`}. Who looks after the pets?
            {t.due.length > 0 && <> Due while you are away: {t.due.map(c => `${c.pet_name}: ${c.title.toLowerCase()} (${fmtDate(c.due_on, false)})`).join(', ')}.</>}
            {' '}<Link to="/pros">Sitters</Link>{t.url && <> · <a href={t.url} target="_blank" rel="noreferrer">The trip</a></>}</div>
        </div>))}

      <div className="tiles">
        <Link to="/care" className={`tile ${o.counts.overdue ? 'tile-bad' : ''}`}>
          <div className="tile-head"><span className="tile-ico"><Icon name="alert" size={14} /></span>Overdue</div>
          <div className="tile-val">{o.counts.overdue}</div>
        </Link>
        <Link to="/care" className="tile">
          <div className="tile-head"><span className="tile-ico"><Icon name="clock" size={14} /></span>Due today or soon</div>
          <div className="tile-val">{o.counts.due + o.counts.soon}</div>
        </Link>
        <Link to="/log" className="tile">
          <div className="tile-head"><span className="tile-ico"><Icon name="wallet" size={14} /></span>Spent this year</div>
          <div className="tile-val">{money(spent, cur, true)}</div>
          <div className="muted small">{before ? `${money(before, cur, true)} by this time last year` : 'nothing logged last year'}</div>
        </Link>
        <Link to="/pets" className="tile">
          <div className="tile-head"><span className="tile-ico"><Icon name="paw" size={14} /></span>Pets</div>
          <div className="tile-val">{live.length}</div>
        </Link>
      </div>

      <div className="pet-grid">
        <Card title="Needs doing" flush actions={<Link to="/care" className="btn ghost sm">All care</Link>}>
          {o.attention.length === 0 ? <p className="muted pad">All done. Nothing is overdue or due in the next days.</p>
            : <div className="list">{o.attention.map(j => <CareRow key={j.id} care={j} showPet={many} onChanged={reload} />)}</div>}
        </Card>
        <Card title="Coming up" sub="The next two months" flush>
          {o.upcoming.length === 0 ? <p className="muted pad">Nothing planned in the next two months.</p>
            : <div className="list">{o.upcoming.map(j => <CareRow key={j.id} care={j} showPet={many} onChanged={reload} />)}</div>}
        </Card>
      </div>

      <div className="pet-grid">
        <Card title="Recent visits and care" flush actions={<button type="button" className="btn ghost sm" onClick={() => openCreate('record')}><Icon name="plus" size={14} />Add to the log</button>}>
          {o.recent.length === 0 ? <Empty title="Nothing logged yet" icon="note">Vet visits, vaccines, treatments and what they cost.</Empty>
            : <div className="list">{o.recent.map(r => <RecordRow key={r.id} r={r} showPet={many} />)}</div>}
        </Card>
        <div className="stack">
          {o.ending.length > 0 && <Card title="Runs out soon" sub="Vaccines and insurance" flush>
            <div className="list">{o.ending.map(e => (
              <Link key={`${e.kind}${e.pet_id}${e.title}`} to={e.record_id ? `/log/${e.record_id}` : `/pets/${e.pet_id}`} className="list-row">
                <span className="list-ico"><Icon name={e.kind === 'vaccine' ? 'syringe' : 'shield'} size={16} /></span>
                <span className="grow row-main"><span className="row-title">{e.title}</span><span className="muted small">{e.pet} · {e.days_left < 0 ? `Ran out on ${fmtDate(e.until)}` : `Until ${fmtDate(e.until)}`}</span></span>
                <span className={`pill ${e.days_left < 0 ? 'st-overdue' : 'st-soon'}`}>{e.days_left < 0 ? 'Ran out' : e.days_left === 0 ? 'Today' : `${e.days_left} days left`}</span>
              </Link>))}</div>
          </Card>}
          {o.birthdays.length > 0 && <Card title="Birthdays" flush>
            <div className="list">{o.birthdays.map(b => (
              <Link key={b.pet_id} to={`/pets/${b.pet_id}`} className="list-row">
                <span className="list-ico"><Icon name="cake" size={16} /></span>
                <span className="grow row-main"><span className="row-title">{b.name}{b.turns ? ` turns ${b.turns}` : ''}</span><span className="muted small">{fmtDate(b.date)}</span></span>
                <span className="pill st-ok">{b.days_left === 0 ? 'Today' : b.days_left === 1 ? 'Tomorrow' : `In ${b.days_left} days`}</span>
              </Link>))}</div>
          </Card>}
        </div>
      </div>
    </div>
  )
}
