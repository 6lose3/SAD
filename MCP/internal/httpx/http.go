package httpx

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"mime"
	"net/http"
	"strings"
)

type requestIDKey struct{}

func ID(ctx context.Context) string { id, _ := ctx.Value(requestIDKey{}).(string); return id }

func Token() string {
	var bytes [32]byte
	if _, err := rand.Read(bytes[:]); err != nil {
		panic(err)
	}
	return hex.EncodeToString(bytes[:])
}

func JSON(w http.ResponseWriter, r *http.Request, data any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_ = json.NewEncoder(w).Encode(map[string]any{"data": data, "requestId": ID(r.Context())})
}

func Fail(w http.ResponseWriter, r *http.Request, fault *Fault) {
	value := *fault
	value.RequestID = ID(r.Context())
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(value.Status)
	_ = json.NewEncoder(w).Encode(map[string]any{"error": value, "requestId": value.RequestID})
}

func Decode(w http.ResponseWriter, r *http.Request, value any, limit int64) bool {
	mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mediaType != "application/json" {
		Fail(w, r, NewFault(415, "CONTENT_TYPE", "请使用 application/json"))
		return false
	}
	r.Body = http.MaxBytesReader(w, r.Body, limit)
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	err = decoder.Decode(value)
	if err == nil {
		var extra any
		err = decoder.Decode(&extra)
		if err == io.EOF {
			err = nil
		} else if err == nil {
			err = errors.New("multiple JSON values")
		}
	}
	if err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			Fail(w, r, NewFault(413, "BODY_TOO_LARGE", "请求内容过大"))
		} else {
			Fail(w, r, NewFault(400, "BAD_JSON", "请求 JSON 无效或包含不支持的字段"))
		}
		return false
	}
	return true
}

func Bearer(r *http.Request) string {
	parts := strings.Fields(r.Header.Get("Authorization"))
	if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") {
		return ""
	}
	return parts[1]
}

func Boundary(logger *slog.Logger, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := Token()[:16]
		r = r.WithContext(context.WithValue(r.Context(), requestIDKey{}, id))
		w.Header().Set("X-Request-ID", id)
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		defer func() {
			if recovered := recover(); recovered != nil {
				// The panic value may contain credentials; log its type only.
				logger.Error("request panic", "requestId", id, "type", fmt.Sprintf("%T", recovered))
				fault := NewFault(500, "INTERNAL", "服务发生内部错误，请凭请求编号反馈")
				if strings.HasPrefix(w.Header().Get("Content-Type"), "text/event-stream") {
					fault.RequestID = id
					data, _ := json.Marshal(map[string]any{"type": "error", "error": fault})
					_, _ = fmt.Fprintf(w, "data: %s\n\n", data)
					_ = http.NewResponseController(w).Flush()
				} else {
					Fail(w, r, fault)
				}
			}
		}()
		next.ServeHTTP(w, r)
	})
}
