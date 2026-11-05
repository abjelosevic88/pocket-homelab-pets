// Left column: the add button, sections with what needs doing, your pets — the Pocket Calendar sidebar.
import { useState } from 'react'
import { Link, NavLink } from 'react-router-dom'
import { useApp } from '../lib/app-context'
import { useData } from '../lib/data'
import { livePets } from '../lib/pets'
import { PetBadge } from './Rows'
import { Icon } from './icons'
import { createItems, type CreateKind } from './Layout'
import { type Anchor, Menu, rectOf } from './ui'

export function Sidebar({ onCreate, onNavigate }: { onCreate: (k: CreateKind) => void; onNavigate: () => void }) {
  const { status, settings } = useApp()
  const { pets } = useData()
  const [menu, setMenu] = useState<Anchor | null>(null)
  const title = settings?.title || status?.title || 'Pocket Pets'
  const live = livePets(pets)
  const overdue = live.reduce((n, h) => n + h.overdue, 0)
  const soon = live.reduce((n, h) => n + h.due_soon, 0)
  const nav: { to: string; label: string; icon: string; end?: boolean; count?: string; warn?: boolean }[] = [
    { to: '/', label: 'Overview', icon: 'home', end: true },
    { to: '/care', label: 'Care', icon: 'syringe', count: overdue ? String(overdue) : soon ? String(soon) : undefined, warn: overdue > 0 },
    { to: '/pets', label: 'Pets', icon: 'paw' },
    { to: '/log', label: 'Health log', icon: 'note' },
    { to: '/pros', label: 'Vets & sitters', icon: 'stethoscope' },
  ]
  return (
    <aside className="sidebar" aria-label="Pocket Pets">
      <div className="sb-brand">
        <img src="/favicon.svg" alt="" className="sb-logo" />
        <span className="sb-title">{title !== 'Pocket Pets' ? title : <>Pocket <b>Pets</b></>}</span>
        {status?.version && <span className="sb-version" title={`Version ${status.version}`}>{/^v?\d+\.\d+/.test(status.version) ? 'v' + status.version.replace(/^v/, '').replace(/[-+].*$/, '') : status.version}</span>}
      </div>
      <button type="button" className="btn primary create-btn" aria-haspopup="menu" aria-expanded={!!menu} onClick={e => setMenu(menu ? null : rectOf(e.currentTarget))}>
        <Icon name="plus" size={15} strokeWidth={2.2} />Add<Icon name="chevron-down" size={15} className="create-caret" />
      </button>
      {menu && <Menu anchor={menu} items={createItems(onCreate)} onClose={() => setMenu(null)} width={248} />}

      <nav className="sb-nav" aria-label="Sections">
        {nav.map(n => (
          <NavLink key={n.to} to={n.to} end={n.end} onClick={onNavigate} className={({ isActive }) => `sb-nav-item ${isActive ? 'active' : ''}`}>
            <Icon name={n.icon} size={16} />{n.label}
            {!!n.count && <span className={`sb-count ${n.warn ? 'warn' : ''}`} title={n.warn ? 'Overdue' : undefined}>{n.count}</span>}
          </NavLink>
        ))}
      </nav>

      <section className="sb-sec">
        <h4 className="sb-h"><Link to="/pets" className="sb-h-btn" onClick={onNavigate}>My pets</Link></h4>
        {pets && live.length === 0 && <button type="button" className="sb-row sb-empty" onClick={() => onCreate('pet')}><Icon name="plus" size={14} />Add your pet</button>}
        {live.map(h => (
          <NavLink key={h.id} to={`/pets/${h.id}`} onClick={onNavigate} className={({ isActive }) => `sb-row sb-pet ${isActive ? 'active' : ''}`}>
            <PetBadge pet={h} size={20} />
            <span className="grow ellipsis">{h.name}</span>
            {h.overdue > 0 ? <span className="sb-dot bad" title={`${h.overdue} overdue`}>{h.overdue}</span> : h.due_soon > 0 ? <span className="sb-dot warn" title={`${h.due_soon} due soon`}>{h.due_soon}</span> : null}
          </NavLink>
        ))}
      </section>

      <div className="sb-foot">
        <Link to="/settings" className="sb-foot-link" onClick={onNavigate}><Icon name="settings" size={15} />Settings</Link>
        <button type="button" className="sb-foot-link" onClick={() => { onNavigate(); window.dispatchEvent(new CustomEvent('ppt:shortcuts')) }}><Icon name="keyboard" size={15} />Shortcuts</button>
      </div>
    </aside>
  )
}
