package store

import (
	"context"
	"database/sql"
	"errors"
	"slices"
	"time"

	"github.com/uptrace/bun"
	"sad/be/internal/httpx"
)

const AgentHistoryLimit = 20

type Conversation struct {
	bun.BaseModel `bun:"table:conversations,alias:c"`
	UserID        string    `json:"-" bun:"user_id,pk"`
	ID            string    `json:"id" bun:"id,pk"`
	Title         string    `json:"title"`
	Model         string    `json:"model"`
	CreatedAt     time.Time `json:"createdAt"`
	UpdatedAt     time.Time `json:"updatedAt"`
}

type Message struct {
	bun.BaseModel  `bun:"table:messages,alias:m"`
	UserID         string    `json:"-" bun:"user_id,pk"`
	ConversationID string    `json:"-" bun:"conversation_id,pk"`
	ID             string    `json:"id" bun:"id,pk"`
	Sequence       int64     `json:"sequence"`
	Role           string    `json:"role"`
	Content        string    `json:"content"`
	Source         string    `json:"source,omitempty"`
	Time           string    `json:"time,omitempty" bun:"legacy_time"`
	RunID          *string   `json:"runId,omitempty"`
	CreatedAt      time.Time `json:"createdAt"`
}

type Run struct {
	bun.BaseModel  `bun:"table:conversation_runs,alias:r"`
	UserID         string     `json:"-" bun:"user_id"`
	ID             string     `json:"id" bun:"id,pk"`
	ConversationID string     `json:"conversationId"`
	Model          string     `json:"model"`
	Status         string     `json:"status"`
	ErrorCode      string     `json:"errorCode,omitempty"`
	CreatedAt      time.Time  `json:"createdAt"`
	FinishedAt     *time.Time `json:"finishedAt,omitempty"`
}

type List struct {
	Items   []Conversation `json:"items"`
	HasMore bool           `json:"hasMore"`
}

type History struct {
	Conversation Conversation `json:"conversation"`
	Messages     []Message    `json:"messages"`
	LatestRun    *Run         `json:"latestRun"`
	HasMore      bool         `json:"hasMore"`
}

type Conversations struct{ db *bun.DB }

// NewConversations borrows the application database. The application owns its lifetime.
func NewConversations(db *bun.DB) *Conversations { return &Conversations{db: db} }

// RecoverInterrupted is called once at startup by the single BE process.
func (s *Conversations) RecoverInterrupted(ctx context.Context) error {
	_, err := s.db.NewUpdate().Model((*Run)(nil)).
		Set("status = ?", "canceled").
		Set("error_code = ?", "SERVER_RESTARTED").
		Set("finished_at = CURRENT_TIMESTAMP").
		Where("status = ?", "running").Exec(ctx)
	return err
}

func missing(err error) error {
	if errors.Is(err, sql.ErrNoRows) {
		return httpx.NewFault(404, "CONVERSATION_NOT_FOUND", "对话不存在或已删除")
	}
	return err
}

func (s *Conversations) List(ctx context.Context, userID, query string, offset, limit int) (List, error) {
	result := List{Items: []Conversation{}}
	err := s.db.NewSelect().Model(&result.Items).
		Where("c.user_id = ?", userID).
		Where(`(? = '' OR strpos(lower(c.title), lower(?)) > 0 OR EXISTS (
            SELECT 1 FROM messages m WHERE m.user_id = c.user_id AND m.conversation_id = c.id
                AND strpos(lower(m.content), lower(?)) > 0))`, query, query, query).
		OrderExpr("c.updated_at DESC, c.id DESC").Limit(int64(limit + 1)).Offset(int64(offset)).
		Scan(ctx)
	if err != nil {
		return List{}, err
	}
	if len(result.Items) > limit {
		result.HasMore = true
		result.Items = result.Items[:limit]
	}
	return result, nil
}

func (s *Conversations) Create(ctx context.Context, userID, title, model string) (Conversation, error) {
	c := Conversation{UserID: userID, ID: httpx.Token(), Title: title, Model: model}
	_, err := s.db.NewInsert().Model(&c).
		Column("user_id", "id", "title", "model").
		Returning("created_at, updated_at").Exec(ctx)
	return c, err
}

func (s *Conversations) Rename(ctx context.Context, userID, id, title string) (Conversation, error) {
	c := Conversation{}
	err := s.db.NewUpdate().Model(&c).
		Set("title = ?", title).Set("updated_at = CURRENT_TIMESTAMP").
		Where("user_id = ?", userID).Where("id = ?", id).
		Returning("*").Scan(ctx)
	return c, missing(err)
}

func (s *Conversations) Delete(ctx context.Context, userID, id string) error {
	return s.db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		if err := lockConversation(ctx, tx, userID, id); err != nil {
			return err
		}
		if err := idle(ctx, tx, userID, id); err != nil {
			return err
		}
		_, err := tx.NewDelete().Model((*Conversation)(nil)).
			Where("user_id = ?", userID).Where("id = ?", id).Exec(ctx)
		return err
	})
}

func (s *Conversations) History(ctx context.Context, userID, id string, before int64, limit int) (History, error) {
	// One snapshot keeps the execution status consistent with the returned messages.
	h := History{Messages: []Message{}}
	err := s.db.RunInTx(ctx, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true}, func(ctx context.Context, tx bun.Tx) error {
		if err := tx.NewSelect().Model(&h.Conversation).
			Where("user_id = ?", userID).Where("id = ?", id).Scan(ctx); err != nil {
			return missing(err)
		}
		var err error
		h.Messages, err = readMessages(ctx, tx, userID, id, before, limit+1)
		if err != nil {
			return err
		}
		if len(h.Messages) > limit {
			h.HasMore = true
			h.Messages = h.Messages[1:]
		}
		var run Run
		err = tx.NewSelect().Model(&run).
			Where("user_id = ?", userID).Where("conversation_id = ?", id).
			OrderExpr("created_at DESC, id DESC").Limit(1).Scan(ctx)
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		h.LatestRun = &run
		return nil
	})
	return h, err
}

func readMessages(ctx context.Context, tx bun.Tx, userID, id string, before int64, limit int) ([]Message, error) {
	items := []Message{}
	query := tx.NewSelect().Model(&items).
		Where("user_id = ?", userID).Where("conversation_id = ?", id).
		OrderExpr("sequence DESC").Limit(int64(limit))
	if before != 0 {
		query.Where("sequence < ?", before)
	}
	if err := query.Scan(ctx); err != nil {
		return nil, err
	}
	slices.Reverse(items)
	return items, nil
}

func lockConversation(ctx context.Context, tx bun.Tx, userID, id string) error {
	var found string
	return missing(tx.NewSelect().Model((*Conversation)(nil)).Column("id").
		Where("user_id = ?", userID).Where("id = ?", id).
		For("UPDATE").Scan(ctx, &found))
}

func idle(ctx context.Context, tx bun.Tx, userID, id string) error {
	running, err := tx.NewSelect().Model((*Run)(nil)).
		Where("user_id = ?", userID).Where("conversation_id = ?", id).
		Where("status = ?", "running").Exists(ctx)
	if err != nil {
		return err
	}
	if running {
		return httpx.NewFault(409, "CONVERSATION_BUSY", "该对话正在执行，请先停止或等待完成")
	}
	return nil
}

func insertMessage(ctx context.Context, tx bun.Tx, userID, id, runID, role, content string) (Message, error) {
	m := Message{UserID: userID, ConversationID: id, ID: httpx.Token(), Role: role, Content: content, RunID: &runID}
	_, err := tx.NewInsert().Model(&m).
		Column("user_id", "conversation_id", "id", "sequence", "run_id", "role", "content").
		Value("sequence", "(SELECT COALESCE(MAX(sequence), 0) + 1 FROM messages WHERE user_id = ? AND conversation_id = ?)", userID, id).
		Returning("sequence, created_at").Exec(ctx)
	return m, err
}

func (s *Conversations) Start(ctx context.Context, userID, id, model, content string) (Run, Message, []Message, error) {
	run := Run{UserID: userID, ID: httpx.Token(), ConversationID: id, Model: model, Status: "running"}
	var message Message
	var history []Message
	err := s.db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		if err := lockConversation(ctx, tx, userID, id); err != nil {
			return err
		}
		if err := idle(ctx, tx, userID, id); err != nil {
			return err
		}
		if _, err := tx.NewInsert().Model(&run).
			Column("id", "user_id", "conversation_id", "model", "status").
			Returning("created_at").Exec(ctx); err != nil {
			return err
		}
		var err error
		message, err = insertMessage(ctx, tx, userID, id, run.ID, "user", content)
		if err != nil {
			return err
		}
		if _, err := tx.NewUpdate().Model((*Conversation)(nil)).
			Set("model = ?", model).Set("updated_at = CURRENT_TIMESTAMP").
			Where("user_id = ?", userID).Where("id = ?", id).Exec(ctx); err != nil {
			return err
		}
		history, err = readMessages(ctx, tx, userID, id, 0, AgentHistoryLimit+1)
		return err
	})
	return run, message, history, err
}

func (s *Conversations) AppendAssistant(ctx context.Context, userID string, run Run, content string) (Message, error) {
	var m Message
	err := s.db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		if err := lockConversation(ctx, tx, userID, run.ConversationID); err != nil {
			return err
		}
		var err error
		m, err = insertMessage(ctx, tx, userID, run.ConversationID, run.ID, "assistant", content)
		if err != nil {
			return err
		}
		_, err = tx.NewUpdate().Model((*Conversation)(nil)).Set("updated_at = CURRENT_TIMESTAMP").
			Where("user_id = ?", userID).Where("id = ?", run.ConversationID).Exec(ctx)
		return err
	})
	return m, err
}

func (s *Conversations) Finish(ctx context.Context, userID string, run Run, status, code string) (Run, error) {
	run.Status = status
	run.ErrorCode = code
	err := s.db.NewUpdate().Model(&run).
		Set("status = ?", status).Set("error_code = ?", code).Set("finished_at = CURRENT_TIMESTAMP").
		Where("user_id = ?", userID).Where("conversation_id = ?", run.ConversationID).Where("id = ?", run.ID).
		Returning("finished_at").Scan(ctx)
	return run, err
}

func (s *Conversations) Run(ctx context.Context, userID, id string) (Run, error) {
	var run Run
	err := s.db.NewSelect().Model(&run).
		Where("user_id = ?", userID).Where("id = ?", id).Scan(ctx)
	if errors.Is(err, sql.ErrNoRows) {
		return run, httpx.NewFault(404, "RUN_NOT_FOUND", "执行记录不存在")
	}
	return run, err
}
