package store

import (
	"context"
	"encoding/json"

	"github.com/uptrace/bun"
)

type Profile struct {
	Name       string `json:"name"`
	Email      string `json:"email"`
	Department string `json:"department"`
	Grade      string `json:"grade"`
	Avatar     string `json:"avatar"`
}

type Preferences struct {
	Tasks    bool `json:"tasks"`
	Services bool `json:"services"`
	Quota    bool `json:"quota"`
	Mail     bool `json:"mail"`
}

type Workspace struct {
	EnabledServices  []string        `json:"enabledServices"`
	Tasks            json.RawMessage `json:"tasks"`
	Models           json.RawMessage `json:"models"`
	Notices          json.RawMessage `json:"notices"`
	DefaultModel     string          `json:"defaultModel"`
	SidebarCollapsed bool            `json:"sidebarCollapsed"`
	Preferences      Preferences     `json:"preferences"`
	UsageThreshold   int             `json:"usageThreshold"`
}

type State struct {
	Workspace
	Profile       Profile         `json:"profile"`
	AgentServices map[string]bool `json:"-"`
}

func Empty() State {
	return State{
		Workspace: Workspace{
			EnabledServices: []string{},
			Tasks:           json.RawMessage(`[]`),
			Models:          json.RawMessage(`[]`),
			Notices:         json.RawMessage(`[]`),
			UsageThreshold:  80,
		},
	}
}

type userRow struct {
	bun.BaseModel `bun:"table:users,alias:u"`
	ID            string `bun:"id,pk"`
	Profile       `bun:"embed:"`
}

type workspaceRow struct {
	bun.BaseModel `bun:"table:workspaces,alias:w"`
	UserID        string        `bun:"user_id,pk"`
	Body          workspaceBody `bun:"body,type:jsonb"`
}

type workspaceBody struct {
	Workspace
	AgentServices map[string]bool `json:"agentServices,omitempty"`
}

type Workspaces struct{ db *bun.DB }

// NewWorkspaces borrows the application database. The application owns its lifetime.
func NewWorkspaces(db *bun.DB) *Workspaces { return &Workspaces{db: db} }

func (s *Workspaces) Load(ctx context.Context, userID string) (State, error) {
	var row struct {
		Body         workspaceBody `bun:"body,type:jsonb"`
		HasWorkspace bool          `bun:"has_workspace"`
		Profile      `bun:"embed:"`
	}
	err := s.db.NewSelect().
		Model((*userRow)(nil)).
		ColumnExpr("w.body, w.user_id IS NOT NULL AS has_workspace, u.name, u.email, u.department, u.grade, u.avatar").
		Join("LEFT JOIN workspaces AS w ON w.user_id = u.id").
		Where("u.id = ?", userID).
		Scan(ctx, &row)
	if err != nil {
		return State{}, err
	}
	if !row.HasWorkspace {
		state := Empty()
		state.Profile = row.Profile
		return state, nil
	}
	return State{Workspace: row.Body.Workspace, Profile: row.Profile, AgentServices: row.Body.AgentServices}, nil
}

// Save preserves the independent settings and the retired service records.
func (s *Workspaces) Save(ctx context.Context, userID string, body Workspace) (map[string]bool, error) {
	body.Preferences = Preferences{}
	body.UsageThreshold = 80
	row := workspaceRow{UserID: userID, Body: workspaceBody{Workspace: body}}
	err := s.db.NewInsert().Model(&row).Column("user_id", "body").
		On("CONFLICT (user_id) DO UPDATE").
		Set(`body = EXCLUDED.body || jsonb_build_object('preferences', w.body->'preferences', 'usageThreshold', w.body->'usageThreshold',
			'agentServices', COALESCE(w.body->'agentServices', '{}'::jsonb))
			|| CASE WHEN w.body->'services' IS NOT NULL THEN jsonb_build_object('services', w.body->'services') ELSE '{}'::jsonb END`).
		Set("updated_at = CURRENT_TIMESTAMP").Returning("body").Scan(ctx)
	return row.Body.AgentServices, err
}

func (s *Workspaces) SaveAgentService(ctx context.Context, userID, serviceID string, enabled bool) error {
	body := workspaceBody{Workspace: Empty().Workspace, AgentServices: map[string]bool{serviceID: enabled}}
	row := workspaceRow{UserID: userID, Body: body}
	_, err := s.db.NewInsert().Model(&row).Column("user_id", "body").
		On("CONFLICT (user_id) DO UPDATE").
		Set(`body = jsonb_set(w.body, '{agentServices}',
			COALESCE(w.body->'agentServices', '{}'::jsonb) || (EXCLUDED.body->'agentServices'))`).
		Set("updated_at = CURRENT_TIMESTAMP").Exec(ctx)
	return err
}

func (s *Workspaces) SaveProfile(ctx context.Context, userID, name, department, grade string) error {
	_, err := s.db.ExecContext(ctx, "UPDATE users SET name = ?, department = ?, grade = ?, updated_at = CURRENT_TIMESTAMP WHERE id = ?", name, department, grade, userID)
	return err
}

func (s *Workspaces) SaveAvatar(ctx context.Context, userID, avatar string) error {
	_, err := s.db.ExecContext(ctx, "UPDATE users SET avatar = ?, updated_at = CURRENT_TIMESTAMP WHERE id = ?", avatar, userID)
	return err
}

func (s *Workspaces) SavePreferences(ctx context.Context, userID string, preferences Preferences) error {
	return s.saveSetting(ctx, userID, "preferences", preferences)
}

func (s *Workspaces) SaveUsageThreshold(ctx context.Context, userID string, threshold int) error {
	return s.saveSetting(ctx, userID, "usageThreshold", threshold)
}

func (s *Workspaces) saveSetting(ctx context.Context, userID, key string, value any) error {
	data, err := json.Marshal(value)
	if err != nil {
		return err
	}
	body, err := json.Marshal(Empty().Workspace)
	if err != nil {
		return err
	}
	_, err = s.db.ExecContext(ctx, `INSERT INTO workspaces (user_id, body)
        VALUES (?, jsonb_set(?::jsonb, ARRAY[?]::text[], ?::jsonb))
        ON CONFLICT (user_id) DO UPDATE SET body = jsonb_set(workspaces.body, ARRAY[?]::text[], ?::jsonb), updated_at = CURRENT_TIMESTAMP`,
		userID, string(body), key, string(data), key, string(data))
	return err
}
