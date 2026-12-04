// Package fazpi provides a client for the Fazpi public inference API.
package fazpi

import "time"

type Target struct {
	Type string `json:"type"`
	ID   string `json:"id"`
}
type Agent struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}
type Conversation struct {
	ID        string    `json:"id"`
	Target    Target    `json:"target"`
	CreatedAt time.Time `json:"created_at"`
}
type File struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	MediaType string `json:"media_type"`
	Size      int64  `json:"size"`
}
type Message struct {
	RunID          string    `json:"run_id,omitempty"`
	Files          []File    `json:"files,omitempty"`
	Incomplete     bool      `json:"incomplete,omitempty"`
	ID             string    `json:"id"`
	ConversationID string    `json:"conversation_id"`
	Role           string    `json:"role"`
	Text           string    `json:"text"`
	Agent          *Agent    `json:"agent"`
	CreatedAt      time.Time `json:"created_at"`
}
type RunStatus string

const (
	RunQueued     RunStatus = "queued"
	RunRunning    RunStatus = "running"
	RunCancelling RunStatus = "cancelling"
	RunCompleted  RunStatus = "completed"
	RunFailed     RunStatus = "failed"
	RunCancelled  RunStatus = "cancelled"
)

type APIErrorBody struct {
	Code      string `json:"code"`
	Message   string `json:"message"`
	RequestID string `json:"request_id"`
}
type Run struct {
	ID             string        `json:"id"`
	ConversationID string        `json:"conversation_id"`
	Status         RunStatus     `json:"status"`
	CreatedAt      time.Time     `json:"created_at"`
	Error          *APIErrorBody `json:"error"`
}
type MessagePage struct {
	Data       []Message `json:"data"`
	NextCursor *string   `json:"next_cursor"`
}
type CreateConversationParams struct {
	SubjectID string `json:"subject_id"`
	Target    Target `json:"target"`
}

// InputFile contains PDF bytes; encoding/json encodes Content as standard base64.
type InputFile struct {
	Name    string `json:"name"`
	Content []byte `json:"content_base64"`
}
type CreateMessageParams struct {
	Text  string      `json:"text"`
	Files []InputFile `json:"files,omitempty"`
}

// PublicEvent.ID is a string so event cursors never lose integer precision.
type PublicEvent struct {
	Activity       *Activity `json:"activity,omitempty"`
	ID             string    `json:"id"`
	Type           string    `json:"type"`
	ConversationID string    `json:"conversation_id"`
	RunID          string    `json:"run_id"`
	Agent          *Agent    `json:"agent,omitempty"`
	Delta          *string   `json:"delta,omitempty"`
	Message        *Message  `json:"message,omitempty"`
	Run            *Run      `json:"run,omitempty"`
}

type Activity struct {
	Kind     string `json:"kind"`
	Phase    string `json:"phase"`
	Label    string `json:"label"`
	ToolName string `json:"tool_name,omitempty"`
	CallID   string `json:"call_id,omitempty"`
}
