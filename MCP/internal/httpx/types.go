package httpx

import "time"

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

type Result struct {
	Mode      string    `json:"mode"`
	Source    string    `json:"source"`
	FetchedAt time.Time `json:"fetchedAt"`
	Data      any       `json:"data"`
}
