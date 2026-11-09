package account

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"errors"
	"fmt"
	"math/big"
	"regexp"
	"time"

	"github.com/uptrace/bun"
	"golang.org/x/crypto/bcrypt"
	"sad/be/internal/httpx"
)

type Store struct {
	db     *bun.DB
	mailer Mailer
}

func New(db *bun.DB, mailer Mailer) *Store { return &Store{db, mailer} }

var studentIDPattern = regexp.MustCompile(`^[0-9]{1,32}$`)

func ValidateStudentID(id string) error {
	if !studentIDPattern.MatchString(id) {
		return httpx.NewFault(400, "INVALID_ACCOUNT", "学号应为 1–32 位数字")
	}
	return nil
}
func ValidatePassword(password string) error {
	if len(password) < 8 || len(password) > 72 {
		return httpx.NewFault(400, "INVALID_PASSWORD", "本站密码应为 8–72 字节")
	}
	return nil
}
func Email(id string) string            { return id + "@tongji.edu.cn" }
func codeHash(id, code string) [32]byte { return sha256.Sum256([]byte(id + ":" + code)) }
func taken() error {
	return httpx.NewFault(409, "ACCOUNT_EXISTS", "该学号已注册，请直接登录")
}
func invalidCode() error {
	return httpx.NewFault(400, "INVALID_CODE", "邮箱验证码错误、已过期或尝试次数已用完，请重新获取")
}

func (s *Store) SendCode(ctx context.Context, id string) error {
	n, err := rand.Int(rand.Reader, big.NewInt(1000000))
	if err != nil {
		return err
	}
	code := fmt.Sprintf("%06d", n.Int64())
	hash := codeHash(id, code)
	return s.db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		var exists bool
		if err := tx.NewRaw("SELECT EXISTS(SELECT 1 FROM users WHERE id = ? AND password_hash IS NOT NULL)", id).Scan(ctx, &exists); err != nil {
			return err
		}
		if exists {
			return taken()
		}
		result, err := tx.ExecContext(ctx, `INSERT INTO registration_codes (student_id, code_hash, expires_at)
            VALUES (?, ?, CURRENT_TIMESTAMP + INTERVAL '10 minutes')
            ON CONFLICT (student_id) DO UPDATE SET code_hash = EXCLUDED.code_hash,
                expires_at = EXCLUDED.expires_at, sent_at = CURRENT_TIMESTAMP, attempts = 0
            WHERE registration_codes.sent_at <= CURRENT_TIMESTAMP - INTERVAL '60 seconds'`, id, hash[:])
		if err != nil {
			return err
		}
		count, err := result.RowsAffected()
		if err != nil {
			return err
		}
		if count == 0 {
			return httpx.NewFault(429, "CODE_TOO_FREQUENT", "请等待 60 秒后再获取验证码")
		}
		if err := s.mailer.SendCode(ctx, Email(id), code); err != nil {
			var fault *httpx.Fault
			if errors.As(err, &fault) {
				return err
			}
			return httpx.NewFault(502, "MAIL_SEND_FAILED", "验证码邮件发送失败，请稍后重试")
		}
		return nil
	})
}

func (s *Store) Register(ctx context.Context, id, password, code string) error {
	passwordHash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	var rejected error
	err = s.db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		var row struct {
			CodeHash  []byte
			ExpiresAt time.Time
			Attempts  int
		}
		err := tx.NewRaw("SELECT code_hash, expires_at, attempts FROM registration_codes WHERE student_id = ? FOR UPDATE", id).Scan(ctx, &row)
		if errors.Is(err, sql.ErrNoRows) {
			return invalidCode()
		}
		if err != nil {
			return err
		}
		if !time.Now().Before(row.ExpiresAt) || row.Attempts >= 5 {
			return invalidCode()
		}
		hash := codeHash(id, code)
		if subtle.ConstantTimeCompare(hash[:], row.CodeHash) != 1 {
			_, err := tx.ExecContext(ctx, "UPDATE registration_codes SET attempts = attempts + 1 WHERE student_id = ?", id)
			rejected = invalidCode()
			return err
		}
		result, err := tx.ExecContext(ctx, `INSERT INTO users
            (id, password_hash, email_verified_at, name, email, department, grade, avatar)
            VALUES (?, ?, CURRENT_TIMESTAMP, ?, ?, '', '', '')
            ON CONFLICT (id) DO UPDATE SET password_hash = EXCLUDED.password_hash,
                email_verified_at = EXCLUDED.email_verified_at, email = EXCLUDED.email, updated_at = CURRENT_TIMESTAMP
            WHERE users.password_hash IS NULL`, id, string(passwordHash), id, Email(id))
		if err != nil {
			return err
		}
		count, err := result.RowsAffected()
		if err != nil {
			return err
		}
		if count == 0 {
			return taken()
		}
		_, err = tx.ExecContext(ctx, "DELETE FROM registration_codes WHERE student_id = ?", id)
		return err
	})
	if err != nil {
		return err
	}
	return rejected
}

func (s *Store) Login(ctx context.Context, id, password string) error {
	var hash string
	err := s.db.NewRaw("SELECT password_hash FROM users WHERE id = ? AND password_hash IS NOT NULL", id).Scan(ctx, &hash)
	if errors.Is(err, sql.ErrNoRows) {
		return httpx.NewFault(401, "INVALID_LOGIN", "学号或本站密码错误")
	}
	if err != nil {
		return err
	}
	if bcrypt.CompareHashAndPassword([]byte(hash), []byte(password)) != nil {
		return httpx.NewFault(401, "INVALID_LOGIN", "学号或本站密码错误")
	}
	return nil
}

func (s *Store) CampusPassword(ctx context.Context, id string) (string, error) {
	var password string
	err := s.db.NewRaw("SELECT campus_password FROM users WHERE id = ?", id).Scan(ctx, &password)
	return password, err
}
func (s *Store) SaveCampusPassword(ctx context.Context, id, password string) error {
	_, err := s.db.ExecContext(ctx, "UPDATE users SET campus_password = ?, updated_at = CURRENT_TIMESTAMP WHERE id = ?", password, id)
	return err
}
