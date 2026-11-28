package store

import "strings"

// User is an account on this box.
type User struct {
	ID           int64  `json:"id"`
	Email        string `json:"email"`
	Name         string `json:"name"`
	PasswordHash string `json:"-"`
	Role         string `json:"role"` // admin | member
	CreatedAt    string `json:"created_at"`
}

// APIToken is a personal access token (hash stored, plaintext shown once).
type APIToken struct {
	ID         int64   `json:"id"`
	UserID     int64   `json:"user_id"`
	Name       string  `json:"name"`
	Prefix     string  `json:"prefix"`
	LastUsedAt *string `json:"last_used_at"`
	CreatedAt  string  `json:"created_at"`
}

// Pet is one animal someone looks after.
type Pet struct {
	ID           int64  `json:"id"`
	UserID       int64  `json:"-"`
	Name         string `json:"name"`
	Species      string `json:"species"`
	Breed        string `json:"breed"`
	Sex          string `json:"sex"`
	Neutered     bool   `json:"neutered"`
	BornOn       string `json:"born_on"`
	Color        string `json:"color"`
	Microchip    string `json:"microchip"`
	PassportNo   string `json:"passport_no"`
	Food         string `json:"food"`
	Allergies    string `json:"allergies"`
	Conditions   string `json:"conditions"`
	Insurer      string `json:"insurer"`
	PolicyNo     string `json:"policy_no"`
	InsuredUntil string `json:"insured_until"`
	VetID        *int64 `json:"vet_id"`
	Currency     string `json:"currency"`
	MoneyTag     string `json:"money_tag"`
	Notes        string `json:"notes"`
	PassedOn     string `json:"passed_on"`
	Archived     bool   `json:"archived"`
	Sort         int    `json:"sort"`
	CreatedAt    string `json:"created_at"`
	UpdatedAt    string `json:"updated_at"`
	// Share is who else sees the pet and everything under it (Core spaces):
	// "" only the owner, "household", "space:<n>".
	Share string `json:"share"`

	Mine      bool    `json:"mine"`       // the person asking owns it
	OwnerName string  `json:"owner_name"` // who owns it (shown as "From Ana" when not mine)
	VetName   string  `json:"vet_name"`
	VetPhone  string  `json:"vet_phone"`
	Open      int     `json:"open_care"`
	Overdue   int     `json:"overdue"`
	DueSoon   int     `json:"due_soon"`
	NextDue   string  `json:"next_due"`
	LastVisit string  `json:"last_visit"`
	Weight    *Weight `json:"weight"`
	Spent     int64   `json:"spent_year"`
	AgeYears  *int    `json:"age_years"`
	AgeMonths *int    `json:"age_months"`
	Birthday  string  `json:"next_birthday"`
}

// Pro is someone who looks after the pets: a vet, a groomer, a sitter.
type Pro struct {
	ID        int64  `json:"id"`
	UserID    int64  `json:"-"`
	Name      string `json:"name"`
	Role      string `json:"role"`
	Company   string `json:"company"`
	Phone     string `json:"phone"`
	Email     string `json:"email"`
	Website   string `json:"website"`
	Address   string `json:"address"`
	Notes     string `json:"notes"`
	Rating    int    `json:"rating"`
	Emergency bool   `json:"emergency"`
	ContactID *int64 `json:"contact_id"`
	CreatedAt string `json:"created_at"`
	UpdatedAt string `json:"updated_at"`

	Visits    int    `json:"visits"`
	LastVisit string `json:"last_visit"`
	Spent     int64  `json:"spent"`
}

// Care is something done for a pet every so often, or once.
type Care struct {
	ID            int64  `json:"id"`
	UserID        int64  `json:"-"`
	PetID         int64  `json:"pet_id"`
	ProID         *int64 `json:"pro_id"`
	Kind          string `json:"kind"`
	Title         string `json:"title"`
	Notes         string `json:"notes"`
	EveryN        int    `json:"every_n"`
	EveryUnit     string `json:"every_unit"`
	DueOn         string `json:"due_on"`
	SoonDays      int    `json:"soon_days"`
	EstCost       *int64 `json:"est_cost"`
	LastDone      string `json:"last_done"`
	DoneCount     int    `json:"done_count"`
	Paused        bool   `json:"paused"`
	FinishedAt    string `json:"finished_at"`
	NotifiedLevel string `json:"-"`
	NotifiedOn    string `json:"-"`
	CalEventID    *int64 `json:"cal_event_id"`
	CalSynced     string `json:"-"`
	TaskID        *int64 `json:"task_id"`
	Source        string `json:"source"`
	CreatedAt     string `json:"created_at"`
	UpdatedAt     string `json:"updated_at"`

	Mine       bool   `json:"mine"` // the person asking owns the pet (may change the plan)
	PetName    string `json:"pet_name"`
	PetSpecies string `json:"pet_species"`
	ProName    string `json:"pro_name"`
	Currency   string `json:"currency"`
	Status     string `json:"status"` // overdue | due | soon | ok | paused | done
	DaysLeft   int    `json:"days_left"`
}

// Recurring reports whether the care comes back after it is done.
func (c Care) Recurring() bool { return c.EveryN > 0 }

// Record is one entry in the health log.
type Record struct {
	ID          int64  `json:"id"`
	UserID      int64  `json:"-"`
	PetID       int64  `json:"pet_id"`
	CareID      *int64 `json:"care_id"`
	ProID       *int64 `json:"pro_id"`
	Date        string `json:"date"`
	Kind        string `json:"kind"`
	Title       string `json:"title"`
	Notes       string `json:"notes"`
	ValidUntil  string `json:"valid_until"`
	Cost        int64  `json:"cost"`
	Currency    string `json:"currency"`
	MoneyTxID   *int64 `json:"money_tx_id"`
	MoneyUserID *int64 `json:"money_user_id"`
	Source      string `json:"source"`
	ExternalID  string `json:"external_id"`
	CreatedAt   string `json:"created_at"`
	UpdatedAt   string `json:"updated_at"`
	ByUserID    *int64 `json:"by_user_id"` // who wrote it; nil = the owner

	Mine       bool   `json:"mine"`    // the person asking owns the pet
	ByName     string `json:"by_name"` // who wrote it
	PetName    string `json:"pet_name"`
	PetSpecies string `json:"pet_species"`
	ProName    string `json:"pro_name"`
	CareTitle  string `json:"care_title"`
}

// Weight is one weighing.
type Weight struct {
	ID        int64    `json:"id"`
	UserID    int64    `json:"-"`
	PetID     int64    `json:"pet_id"`
	WeighedOn string   `json:"weighed_on"`
	Kg        float64  `json:"kg"`
	Note      string   `json:"note"`
	Source    string   `json:"source"`
	CreatedAt string   `json:"created_at"`
	Change    *float64 `json:"change"` // kg since the weighing before
	PetName   string   `json:"pet_name,omitempty"`
	ByUserID  *int64   `json:"by_user_id"` // who weighed; nil = the owner
	ByName    string   `json:"by_name"`
	Mine      bool     `json:"mine"` // the person asking owns the pet
}

// Attachment is a paper or link kept with a pet or a log entry.
type Attachment struct {
	ID        int64  `json:"id"`
	UserID    int64  `json:"-"`
	OwnerKind string `json:"owner_kind"`
	OwnerID   int64  `json:"owner_id"`
	Kind      string `json:"kind"` // document | url
	Ref       string `json:"ref"`
	Title     string `json:"title"`
	URL       string `json:"url"`
	CreatedAt string `json:"created_at"`
}

// Settings are the box-wide values plus one person's preferences and their
// own connections. Connection modes: "core" (an app link through Pocket
// Core), "direct" (URL + token) or "off"; "" = not chosen yet.
type Settings struct {
	Title         string `json:"title"`
	SetupComplete bool   `json:"setup_complete"`

	DateFormat string `json:"date_format"`
	TimeFormat string `json:"time_format"`
	WeekStart  int    `json:"week_start"`  // 1 = Monday, 7 = Sunday
	Currency   string `json:"currency"`    // for new pets
	WeightUnit string `json:"weight_unit"` // kg | lb

	// Notifications.
	NotifyCare      bool   `json:"notify_care"`      // care due soon, due, overdue
	NotifyEnding    bool   `json:"notify_ending"`    // a vaccine or the insurance runs out within 30 days
	NotifyBirthdays bool   `json:"notify_birthdays"` // a pet's birthday
	NotifyAway      bool   `json:"notify_away"`      // a trip in Pocket Travel: who looks after them, what falls due
	NotifyHour      int    `json:"notify_hour"`
	NotifyURL       string `json:"notify_url"`
	NotifyFormat    string `json:"notify_format"` // apprise | ntfy | json

	// Pocket Money: vet bills and other costs in the log become transactions.
	MoneyMode       string `json:"money_mode"`
	MoneyURL        string `json:"money_url"`
	MoneyToken      string `json:"money_token"`
	MoneyPublicURL  string `json:"money_public_url"`
	MoneyBook       bool   `json:"money_book"` // tick "Create a transaction" by default
	MoneyAccountID  int64  `json:"money_account_id"`
	MoneyCategoryID int64  `json:"money_category_id"`

	// Pocket Calendar: care due dates as all-day events.
	CalendarMode      string `json:"calendar_mode"`
	CalendarURL       string `json:"calendar_url"`
	CalendarToken     string `json:"calendar_token"`
	CalendarPublicURL string `json:"calendar_public_url"`
	CalendarSync      bool   `json:"calendar_sync"`
	CalendarID        int64  `json:"calendar_id"` // 0 = the person's default calendar

	// Pocket Tasks: "Add to my tasks" on care.
	TasksMode      string `json:"tasks_mode"`
	TasksURL       string `json:"tasks_url"`
	TasksToken     string `json:"tasks_token"`
	TasksPublicURL string `json:"tasks_public_url"`

	// Pocket Contacts: pick the vet or the sitter from your contacts.
	ContactsMode      string `json:"contacts_mode"`
	ContactsURL       string `json:"contacts_url"`
	ContactsToken     string `json:"contacts_token"`
	ContactsPublicURL string `json:"contacts_public_url"`

	// Pocket Documents: the pet passport, lab results, invoices.
	DocumentsMode      string `json:"documents_mode"`
	DocumentsURL       string `json:"documents_url"`
	DocumentsToken     string `json:"documents_token"`
	DocumentsPublicURL string `json:"documents_public_url"`

	// Pocket Travel: trips coming up, so nobody is left without a sitter.
	TravelMode      string `json:"travel_mode"`
	TravelURL       string `json:"travel_url"`
	TravelToken     string `json:"travel_token"`
	TravelPublicURL string `json:"travel_public_url"`

	// AI for care suggestions: Pocket AI through Core, or an
	// OpenAI-compatible API with the person's own key.
	AIProvider    string `json:"ai_provider"` // auto | pocket | openai
	AIPocketModel string `json:"ai_pocket_model"`
	OpenAIKey     string `json:"openai_api_key"`
	OpenAIModel   string `json:"openai_model"`
	OpenAIBaseURL string `json:"openai_base_url"`
}

// SplitTags turns "a, b ,c" into clean lowercase tags.
func SplitTags(s string) []string {
	var out []string
	seen := map[string]bool{}
	for _, t := range strings.Split(s, ",") {
		t = strings.ToLower(strings.TrimSpace(t))
		if t != "" && !seen[t] {
			seen[t] = true
			out = append(out, t)
		}
	}
	return out
}

// JoinTags is the stored form of tags.
func JoinTags(s string) string { return strings.Join(SplitTags(s), ", ") }
