package httpx

import (
	"encoding/json"
	"fmt"
	"net/http"
	"time"
)

type Fault struct {
	Code      string `json:"code"`
	Message   string `json:"message"`
	RequestID string `json:"requestId,omitempty"`
	Status    int    `json:"-"`
}

func (f *Fault) Error() string { return f.Code + ": " + f.Message }

func NewFault(status int, code, message string) *Fault {
	return &Fault{Status: status, Code: code, Message: message}
}

type Envelope struct {
	Data      json.RawMessage `json:"data,omitempty"`
	Error     *Fault          `json:"error,omitempty"`
	RequestID string          `json:"requestId,omitempty"`
}

type Result struct {
	Mode      string    `json:"mode"`
	Source    string    `json:"source"`
	FetchedAt time.Time `json:"fetchedAt"`
	Data      any       `json:"data"`
}

// Remote decodes a response from a trusted internal service without leaking its body on error.
func Remote(resp *http.Response, target any) error {
	defer resp.Body.Close()
	var envelope Envelope
	if err := json.NewDecoder(resp.Body).Decode(&envelope); err != nil {
		return fmt.Errorf("decode internal service response: %w", err)
	}
	if envelope.Error != nil {
		envelope.Error.Status = resp.StatusCode
		return envelope.Error
	}
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("internal service HTTP %d", resp.StatusCode)
	}
	return json.Unmarshal(envelope.Data, target)
}
