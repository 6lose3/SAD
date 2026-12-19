package store

import (
	"context"
	"database/sql"
	"errors"
)

type ConversationSummary struct {
	Content string `bun:"content"`
	Through int64  `bun:"through_sequence"`
}

// EnsureConversationSummaries adds summary storage to databases initialized before this feature.
func (s *Conversations) EnsureConversationSummaries(ctx context.Context) error {
	_, err := s.db.ExecContext(ctx, `
		CREATE TABLE IF NOT EXISTS conversation_summaries (
			user_id TEXT NOT NULL,
			conversation_id TEXT NOT NULL,
			content TEXT NOT NULL,
			through_sequence BIGINT NOT NULL,
			PRIMARY KEY (user_id, conversation_id),
			FOREIGN KEY (user_id, conversation_id) REFERENCES conversations(user_id, id) ON DELETE CASCADE
		)`)
	return err
}

func (s *Conversations) Summary(ctx context.Context, run Run) (ConversationSummary, error) {
	var summary ConversationSummary
	err := s.db.NewSelect().Table("conversation_summaries").Column("content", "through_sequence").
		Where("user_id = ?", run.UserID).Where("conversation_id = ?", run.ConversationID).Scan(ctx, &summary)
	if errors.Is(err, sql.ErrNoRows) {
		return summary, nil
	}
	return summary, err
}

func (s *Conversations) SummaryBatch(ctx context.Context, run Run, after, before int64) ([]Message, error) {
	var messages []Message
	err := s.db.NewSelect().Model(&messages).
		Where("user_id = ?", run.UserID).Where("conversation_id = ?", run.ConversationID).
		Where("sequence > ? AND sequence < ?", after, before).
		OrderExpr("sequence ASC").Limit(AgentHistoryLimit).Scan(ctx)
	return messages, err
}

func (s *Conversations) SaveSummary(ctx context.Context, run Run, summary ConversationSummary) error {
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO conversation_summaries (user_id, conversation_id, content, through_sequence)
		VALUES (?, ?, ?, ?)
		ON CONFLICT (user_id, conversation_id) DO UPDATE
		SET content = EXCLUDED.content, through_sequence = EXCLUDED.through_sequence
		WHERE conversation_summaries.through_sequence < EXCLUDED.through_sequence
	`, run.UserID, run.ConversationID, summary.Content, summary.Through)
	return err
}
