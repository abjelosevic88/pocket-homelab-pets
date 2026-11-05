// Vets & sitters: the people who look after the pets, with the visits and what they cost.
import { useState } from 'react'
import { Link, useNavigate, useParams } from 'react-router-dom'
import { api, V1 } from '../lib/api'
import { announceChange, useOnChange } from '../lib/data'
import { fmtDate } from '../lib/format'
import { ROLE_ICON, ROLE_NAME, money } from '../lib/pets'
import type { Pet, PetRecord, Pro } from '../lib/types'
import { Avatar, Card, Confirm, Empty, Loading, errMsg, useAsync, useToast } from '../components/ui'
import { Icon } from '../components/icons'
import { ProModal, Stars } from '../components/Forms'
import { PetRow, RecordRow } from '../components/Rows'
import { openCreate, useCrumb } from '../components/Layout'

export default function Pros() {
  const [q, setQ] = useState('')
  const { data, reload, error } = useAsync(() => api.get<Pro[]>(`${V1}/pros?q=${encodeURIComponent(q)}`), [q])
  useOnChange(reload)
  const cur = 'EUR'
  return (
    <div className="stack loose">
      <div className="pet-head">
        <div className="grow"><h1 className="pet-title">Vets & sitters</h1><p className="muted">The vet, the emergency clinic, the groomer, the sitter and the walker: who to call, and how it went last time.</p></div>
        <button type="button" className="btn primary" onClick={() => openCreate('pro')}><Icon name="plus" size={15} />Add</button>
      </div>
      <div className="row wrap filters"><input className="search-in" value={q} onChange={e => setQ(e.target.value)} placeholder="Find by name, clinic or role…" aria-label="Find" /></div>
      {error && <div className="callout danger"><Icon name="alert" size={15} />{error}</div>}
      {!data ? <Loading /> : data.length === 0 ? <Empty title={q ? 'Nobody matches' : 'Nobody yet'} icon="stethoscope">Add your vet first, then an emergency clinic open at night, the groomer and whoever looks after the pets when you are away. Or pick them from Pocket Contacts.</Empty> : (
        <Card flush>
          <div className="list">{data.map(p => (
            <Link key={p.id} to={`/pros/${p.id}`} className="list-row">
              <span className="list-ico"><Icon name={ROLE_ICON[p.role] || 'user'} size={16} /></span>
              <span className="grow row-main"><span className="row-title">{p.name}{p.emergency && <span className="badge">24/7</span>}</span><span className="muted small ellipsis">{[ROLE_NAME[p.role] || p.role, p.company !== p.name && p.company, p.visits ? `${p.visits} ${p.visits === 1 ? 'visit' : 'visits'}, last ${fmtDate(p.last_visit, false)}` : ''].filter(Boolean).join(' · ')}</span></span>
              {p.rating > 0 && <Stars value={p.rating} />}
              <span className="tnum row-amount hide-xs">{p.spent ? money(p.spent, cur, true) : ''}</span>
            </Link>))}</div>
        </Card>
      )}
    </div>
  )
}

export function ProPage() {
  const { id } = useParams()
  const navigate = useNavigate()
  const { toast } = useToast()
  const { data, reload, error } = useAsync(() => api.get<{ pro: Pro; records: PetRecord[]; pets: Pet[]; contact_url: string }>(`${V1}/pros/${id}`), [id])
  useOnChange(reload)
  const [modal, setModal] = useState<'' | 'edit' | 'delete'>('')
  useCrumb(data?.pro.name)
  if (error) return <div className="callout danger"><Icon name="alert" size={15} />{error}</div>
  if (!data) return <Loading />
  const p = data.pro
  const cur = data.records[0]?.currency || 'EUR'
  return (
    <div className="stack loose">
      <div className="detail-head">
        <Avatar name={p.name} size={46} />
        <div className="grow"><h1 className="pet-title">{p.name}{p.emergency && <span className="badge">24/7</span>}</h1><p className="muted">{[ROLE_NAME[p.role] || p.role, p.company !== p.name && p.company].filter(Boolean).join(' · ')}</p></div>
        {p.rating > 0 && <Stars value={p.rating} />}
      </div>
      <div className="row wrap toolbar">
        {p.phone && <a className="btn primary" href={`tel:${p.phone.replace(/\s/g, '')}`}><Icon name="phone" size={15} />Call</a>}
        {p.email && <a className="btn" href={`mailto:${p.email}`}><Icon name="mail" size={15} />Email</a>}
        {p.website && <a className="btn" href={p.website} target="_blank" rel="noreferrer"><Icon name="globe" size={15} />Website</a>}
        {data.contact_url && <a className="btn" href={data.contact_url} target="_blank" rel="noreferrer"><Icon name="users" size={15} />In Pocket Contacts</a>}
        <span className="grow" />
        <button type="button" className="btn ghost" onClick={() => setModal('edit')}><Icon name="edit" size={15} />Edit</button>
        <button type="button" className="btn ghost danger-text" onClick={() => setModal('delete')}><Icon name="trash" size={15} />Delete</button>
      </div>
      <div className="pet-grid">
        <div className="stack">
          <Card title="Visits" sub={data.records.length ? `${data.records.length} entries · ${money(p.spent, cur)} in all` : undefined} flush>
            {data.records.length === 0 ? <p className="muted pad">Nothing logged with {p.name} yet.</p> : <div className="list">{data.records.map(r => <RecordRow key={r.id} r={r} />)}</div>}
          </Card>
          {data.pets.length > 0 && <Card title="Their vet for" flush><div className="list">{data.pets.map(x => <PetRow key={x.id} p={x} />)}</div></Card>}
        </div>
        <Card title="Details">
          <dl className="set-dl">
            {p.phone && <div><dt>Phone</dt><dd><a href={`tel:${p.phone.replace(/\s/g, '')}`}>{p.phone}</a></dd></div>}
            {p.email && <div><dt>Email</dt><dd><a href={`mailto:${p.email}`}>{p.email}</a></dd></div>}
            {p.address && <div><dt>Address</dt><dd><a href={`https://www.openstreetmap.org/search?query=${encodeURIComponent(p.address)}`} target="_blank" rel="noreferrer">{p.address}</a></dd></div>}
            {p.website && <div><dt>Website</dt><dd><a href={p.website} target="_blank" rel="noreferrer">{p.website.replace(/^https?:\/\//, '')}</a></dd></div>}
          </dl>
          {p.notes && <p className="notes">{p.notes}</p>}
        </Card>
      </div>
      {modal === 'edit' && <ProModal pro={p} onClose={() => setModal('')} onSaved={reload} />}
      {modal === 'delete' && <Confirm title={`Delete ${p.name}?`} message="Their visits stay in the health log." confirmLabel="Delete"
        onCancel={() => setModal('')} onConfirm={async () => { setModal(''); try { await api.del(`${V1}/pros/${p.id}`); toast('Deleted'); announceChange(); navigate('/pros') } catch (e) { toast(errMsg(e), 'err') } }} />}
    </div>
  )
}
