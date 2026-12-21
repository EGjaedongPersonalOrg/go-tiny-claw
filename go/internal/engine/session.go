// internal/engin/session.go
package engine

import (
	"sync"
	"time"

	"github.com/EGjaedong/go-tiny-claw/internal/schema"
)

// A session represents a continuous human-machine interaction.
// It is responsible for maintaining the complete history of that interaction.
type Session struct {
	ID        string
	WorkDir   string // The physical workspace buond to this session
	CreateAt  time.Time
	UpdatedAt time.Time

	// Store all user inputs, module responses and tool call resutls in this session.
	history []schema.Message
	mu      sync.RWMutex // Read-Write lock to prevent Data Race when concurrent reading and writing to the history
}

func NewSession(id string, workDir string) *Session {
	return &Session{
		ID:        id,
		WorkDir:   workDir,
		CreateAt:  time.Now(),
		UpdatedAt: time.Now(),
		history:   make([]schema.Message, 0),
	}
}

// Append, appends messages to the Session thread-safety
func (session *Session) Append(messages ...schema.Message) {
	session.mu.Lock()
	defer session.mu.Unlock()
	session.history = append(session.history, messages...)
	session.UpdatedAt = time.Now()

	// [Persist Reservation Point]: In a eral industral implementation (Such as Codex),
	// We will save session.history data as jsonl format append to ~/.claw/sessions/xxx.jsonl
	// session.saveToDisk()
}

// GetWorkingMemroy is the core of harness engineering
// Instead of returing the full history, it truncates the most recent N messages from the back to form the Agent's "short-term working memroy"
func (session *Session) GetWorkingMemroy(limit int) []schema.Message {
	session.mu.RLock()
	defer session.mu.RUnlock()

	total := len(session.history)
	if total <= limit || limit <= 0 {
		res := make([]schema.Message, total)
		copy(res, session.history)
		return res
	}

	result := make([]schema.Message, limit)
	copy(result, session.history[total-limit:])

	// 【Defense Mechanism】: LLM APIs strictly require continuity of historical messages!
	// If the first message we truncate happens to be a ToolResult (RoleUser with a ToolCallID),
	// but the ToolCall that triggered this request has been truncated and discarded, the LLM API will return a 400 Bad Request directly.
	// Therefore, if the first entry in the slice is an "orphaned" tool response, we must discard it forcibly and move on to the next normal User/Assistant message
	for len(result) > 0 {
		if result[0].Role == schema.RoleUser && result[0].ToolCallID != "" {
			result = result[1:]
		} else {
			break
		}
	}

	return result
}

// Globe session manager: For multi user | multi client isolation
type SessionManager struct {
	sessions map[string]*Session
	mu       sync.RWMutex
}

var GlobeSessionManager = &SessionManager{
	sessions: make(map[string]*Session),
}

func (sessionManager *SessionManager) GetOrCreateSession(id string, workDir string) *Session {
	sessionManager.mu.Lock()
	defer sessionManager.mu.Unlock()

	if session, exists := sessionManager.sessions[id]; exists {
		return session
	}
	session := NewSession(id, workDir)
	sessionManager.sessions[id] = session
	return session
}
