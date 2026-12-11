package hook

// The JSON bodies the plugin sends (documented in the README). Question messages (new and edited)
// are numbered together per Answer start (BootID + Seq); a ping reports the last number and the
// drops, so a receiver can tell when a message was lost. Every message carries the ticked events.

const (
	EventNewQuestion    = "new_question"
	EventQuestionEdited = "question_edited"
	EventPing           = "ping"

	PingBoot        = "boot"         // the first settings since Answer started (at start or a first save)
	PingConfigSaved = "config_saved" // an admin saved the settings
	PingQuiet       = "quiet"        // nothing sent for QuietPing
)

// User is who posted or edited the question. Absent for actions without a user (admin/system).
type User struct {
	ID          string `json:"id"`
	DisplayName string `json:"display_name,omitempty"`
	URL         string `json:"url,omitempty"`
}

// Question is what a question message says about the question.
type Question struct {
	ID    string
	Title string
	URL   string
	Tags  []string // new questions only (Answer sends no tags with edits)
	User  *User
}

type questionMessage struct {
	Event         string   `json:"event"`
	BootID        string   `json:"boot_id"`
	Seq           int64    `json:"seq"`
	QuestionID    string   `json:"question_id"`
	Title         string   `json:"title,omitempty"`
	QuestionURL   string   `json:"question_url,omitempty"`
	Tags          []string `json:"tags,omitempty"`
	User          *User    `json:"user,omitempty"`
	Events        []string `json:"events"`
	PluginVersion string   `json:"plugin_version"`
}

type pingMessage struct {
	Event         string   `json:"event"`
	BootID        string   `json:"boot_id"`
	LastSeq       int64    `json:"last_seq"` // sent even when 0
	Enabled       bool     `json:"enabled"`
	Dropped       int64    `json:"dropped"`
	Reason        string   `json:"reason"`
	Events        []string `json:"events"`
	PluginVersion string   `json:"plugin_version"`
}
