export interface User { id: number; email: string; name: string; role: 'admin' | 'member'; created_at: string }
export interface APIToken { id: number; user_id: number; name: string; prefix: string; last_used_at: string | null; created_at: string }

export type ConnMode = 'core' | 'direct' | 'off'
export type ConnVia = '' | 'core' | 'direct'
export type AppSlug = 'money' | 'calendar' | 'tasks' | 'contacts' | 'documents' | 'travel'

type ConnFields = { [K in AppSlug as `${K}_mode`]: ConnMode } & { [K in AppSlug as `${K}_via`]: ConnVia } & { [K in AppSlug as `${K}_detail` | `${K}_url` | `${K}_token` | `${K}_public_url` | `${K}_open_url`]: string } & { [K in AppSlug as `${K}_configured`]: boolean }

export type Settings = ConnFields & {
  core_configured: boolean
  core_registered?: boolean
  title: string; date_format: string; time_format: string; week_start: number; currency: string; weight_unit: 'kg' | 'lb'
  notify_care: boolean; notify_ending: boolean; notify_birthdays: boolean; notify_away: boolean; notify_hour: number
  notify_url: string; notify_format: string; notify_configured: boolean
  money_book: boolean; money_account_id: number; money_category_id: number
  calendar_sync: boolean; calendar_id: number
  ai_provider: 'auto' | 'pocket' | 'openai'; ai_pocket_model: string; openai_api_key: string; openai_model: string; openai_base_url: string
  setup_complete: boolean; base_url: string
}

export type Species = 'dog' | 'cat' | 'rabbit' | 'rodent' | 'bird' | 'fish' | 'reptile' | 'horse' | 'other'

export interface Weight { id: number; pet_id: number; weighed_on: string; kg: number; note: string; source: string; created_at: string; change: number | null; pet_name?: string; by_user_id: number | null; by_name: string; mine: boolean }

export interface Pet {
  id: number; name: string; species: Species; breed: string; sex: '' | 'male' | 'female'; neutered: boolean; born_on: string; color: string
  microchip: string; passport_no: string; food: string; allergies: string; conditions: string; insurer: string; policy_no: string; insured_until: string
  vet_id: number | null; currency: string; money_tag: string; notes: string; passed_on: string; archived: boolean; sort: number; created_at: string; updated_at: string
  vet_name: string; vet_phone: string; open_care: number; overdue: number; due_soon: number; next_due: string; last_visit: string; weight: Weight | null
  spent_year: number; age_years: number | null; age_months: number | null; next_birthday: string
  /** Who else sees it (Pocket Core spaces): "" only me, "household", "space:<n>". */
  share: string; mine: boolean; owner_name: string
}

export interface Pro {
  id: number; name: string; role: string; company: string; phone: string; email: string; website: string; address: string; notes: string; rating: number
  emergency: boolean; contact_id: number | null; created_at: string; updated_at: string; visits: number; last_visit: string; spent: number
}

export type CareStatus = 'overdue' | 'due' | 'soon' | 'ok' | 'paused' | 'done'
export type Unit = 'day' | 'week' | 'month' | 'year'
export interface Care {
  id: number; pet_id: number; pro_id: number | null; kind: string; title: string; notes: string; every_n: number; every_unit: Unit
  due_on: string; soon_days: number; est_cost: number | null; last_done: string; done_count: number; paused: boolean; finished_at: string
  cal_event_id: number | null; task_id: number | null; source: string; created_at: string; updated_at: string
  pet_name: string; pet_species: Species; pro_name: string; currency: string; status: CareStatus; days_left: number
  mine: boolean
}

export interface PetRecord {
  id: number; pet_id: number; care_id: number | null; pro_id: number | null; date: string; kind: string; title: string; notes: string; valid_until: string
  cost: number; currency: string; money_tx_id: number | null; money_user_id: number | null; source: string; external_id: string; created_at: string; updated_at: string
  pet_name: string; pet_species: Species; pro_name: string; care_title: string
  by_user_id: number | null; by_name: string; mine: boolean
}

export interface Attachment { id: number; owner_kind: 'pet' | 'record'; owner_id: number; kind: 'document' | 'url'; ref: string; title: string; url: string; created_at: string; open_url: string }

export interface Suggestion { kind: string; title: string; every_n: number; every_unit: Unit; soon_days: number; notes: string }

export interface SpendRow { key: string; currency: string; total: number; count: number }

export interface Ending { kind: 'vaccine' | 'insurance'; pet_id: number; pet: string; title: string; until: string; days_left: number; record_id?: number }
export interface Birthday { pet_id: number; name: string; species: Species; date: string; turns: number | null; days_left: number }
export interface Away { trip_id: number; name: string; destination: string; start: string; end: string; days_until: number; due: Care[]; url: string }
export interface Vaccine { record_id: number; title: string; date: string; valid_until: string; state: '' | 'active' | 'ending' | 'ended'; days_left?: number }

export interface Overview {
  today: string; pets: Pet[]; counts: { overdue: number; due: number; soon: number }; attention: Care[]; upcoming: Care[]; recent: PetRecord[]
  ending: Ending[]; birthdays: Birthday[]; away: Away[]; away_error: string; spent_year: SpendRow[]; spent_last_year_to_date: SpendRow[]
}

export interface MoneyResult { ok: boolean; tx_id?: number; account?: string; url?: string; via?: string; error?: string; skipped?: boolean }

export interface Picked<T> { connected: boolean; detail?: string; items: T[] }
export interface MoneyAccount { id: number; name: string; kind: string; currency: string; everyday: boolean }
export interface MoneyCategory { id: number; name: string; full_name: string }
export interface CalendarItem { id: number; name: string; color: string; writable: boolean; is_default: boolean }
export interface ContactItem { id: number; fn: string; org: string; title: string; emails: string[] | null; phones: string[] | null }
export interface DocumentItem { id: number; title: string; original_name: string; created: string; added_at: string; correspondent_name: string; document_type_name: string }
