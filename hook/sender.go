package hook

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"sync"
	"sync/atomic"
	"time"
)

const (
	QueueSize      = 256
	RequestTimeout = 5 * time.Second
	QuietPing      = 5 * time.Minute // a receiver can treat ~12 minutes of silence as "plugin gone"
	maxTitleRunes  = 300             // Answer caps titles at 150; this only bounds the body
	maxTags        = 20
)

// RetryDelays are the waits before the 2nd and 3rd try (network errors and 5xx only).
var RetryDelays = []time.Duration{2 * time.Second, 10 * time.Second}

// Config is the plugin's settings: where to send, the signing secret, the Answer user id that
// receives new-question notifications, and the ticked events (EventNewQuestion,
// EventQuestionEdited, EventPing).
type Config struct {
	URL            string
	Secret         string
	ReceiverUserID string
	Events         []string
}

// Sends reports whether this event is ticked.
func (c Config) Sends(event string) bool {
	for _, e := range c.Events {
		if e == event {
			return true
		}
	}
	return false
}

type job struct {
	event    string // EventNewQuestion, EventQuestionEdited or EventPing
	seq      int64
	question Question
	reason   string   // pings
	events   []string // the ticked events when the job was queued; nil = read at delivery (quiet pings)
}

// Sender queues messages without ever blocking the caller and delivers them, in order, from one
// goroutine. Safe for concurrent use.
type Sender struct {
	version string
	enabled func() bool // the plugin's switch in Answer's Admin → Plugins
	bootID  string      // new on each Answer start: numbering restarts with it
	client  *http.Client

	// Replaceable in tests
	now         func() time.Time
	quiet       time.Duration
	retryDelays []time.Duration
	infof       func(format string, args ...any)
	warnf       func(format string, args ...any)

	jobs    chan job
	stop    chan struct{}
	started sync.Once
	stopped sync.Once

	mu     sync.RWMutex
	cfg    Config
	booted bool // the first Configure pings "boot", later ones "config_saved"

	order   sync.Mutex // numbering and queueing happen together, so numbers reach the queue in order
	seq     atomic.Int64
	dropped atomic.Int64
}

func NewSender(version string, enabled func() bool) *Sender {
	return &Sender{
		version: version,
		enabled: enabled,
		bootID:  newBootID(),
		client: &http.Client{
			Timeout: RequestTimeout,
			// A redirect could lead anywhere: take the 3xx as the answer (a refusal)
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
		now:         time.Now,
		quiet:       QuietPing,
		retryDelays: RetryDelays,
		infof:       func(string, ...any) {},
		warnf:       func(string, ...any) {},
		jobs:        make(chan job, QueueSize),
		stop:        make(chan struct{}),
	}
}

// SetLogger sends the sender's log lines to Answer's log. Call before Configure.
func (s *Sender) SetLogger(infof, warnf func(format string, args ...any)) {
	s.infof, s.warnf = infof, warnf
}

// Configure applies the settings (Answer calls ConfigReceiver at start and on each save), starts the
// delivery goroutine on first use, and pings (if ticked) so the receiver sees the plugin at once.
func (s *Sender) Configure(cfg Config) {
	cfg.Events = append([]string{}, cfg.Events...) // never null in a message
	s.mu.Lock()
	s.cfg = cfg
	reason := PingConfigSaved
	if !s.booted {
		reason, s.booted = PingBoot, true
	}
	s.mu.Unlock()
	s.started.Do(func() { go s.run() })
	if cfg.Sends(EventPing) {
		s.enqueue(job{event: EventPing, reason: reason, events: cfg.Events})
	}
}

func (s *Sender) Config() Config {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.cfg
}

// LastSeq is the number given to the latest question message.
func (s *Sender) LastSeq() int64 {
	return s.seq.Load()
}

// Question numbers a question message (EventNewQuestion or EventQuestionEdited) and queues it
// without ever blocking: Answer calls Notify on its only notification worker (and the edit patch
// from a goroutine), so waiting here would stall the forum. A full queue or a question without an
// id counts as dropped; the receiver learns it from the numbering. The caller checks Config().Sends.
func (s *Sender) Question(event string, q Question) {
	s.order.Lock()
	defer s.order.Unlock()
	seq := s.seq.Add(1)
	if q.ID == "" {
		s.dropped.Add(1)
		s.warnf("webhook: %s message %d has no question id; dropped", event, seq)
		return
	}
	q.Title = truncate(q.Title, maxTitleRunes)
	if len(q.Tags) > maxTags {
		q.Tags = q.Tags[:maxTags]
	}
	j := job{event: event, seq: seq, question: q, events: s.Config().Events}
	if !s.enqueue(j) {
		s.dropped.Add(1)
		s.warnf("webhook: queue full; %s %s (message %d) dropped", event, q.ID, seq)
	}
}

// Stop ends the delivery goroutine (tests; Answer has no plugin shutdown hook).
func (s *Sender) Stop() {
	s.stopped.Do(func() { close(s.stop) })
}

// enqueue never waits: the default branch runs when the channel is full.
func (s *Sender) enqueue(j job) bool {
	select {
	case s.jobs <- j:
		return true
	default:
		return false
	}
}

func (s *Sender) run() {
	quiet := time.NewTimer(s.quiet)
	defer quiet.Stop()
	for {
		select {
		case <-s.stop:
			return
		case j := <-s.jobs:
			s.deliver(j)
		case <-quiet.C:
			if s.Config().Sends(EventPing) {
				s.deliver(job{event: EventPing, reason: PingQuiet})
			}
		}
		restart(quiet, s.quiet)
	}
}

// restart re-arms the quiet timer; draining first makes it correct under any Go timer semantics.
func restart(t *time.Timer, d time.Duration) {
	if !t.Stop() {
		select {
		case <-t.C:
		default:
		}
	}
	t.Reset(d)
}

// deliver posts one message: 2xx = done; network errors and 5xx are retried; anything else (a
// refusal: bad secret, bad message, a redirect) is final. A question message that never arrives
// counts as dropped, which the next ping reports.
func (s *Sender) deliver(j job) {
	cfg := s.Config()
	if cfg.URL == "" || cfg.Secret == "" {
		s.lost(j)
		return
	}
	body, err := s.body(j)
	if err != nil {
		s.warnf("webhook: can't encode the %s message: %v", j.event, err)
		s.lost(j)
		return
	}
	for attempt := 0; ; attempt++ {
		status, err := s.post(cfg, j.event, body)
		if err == nil && status >= 200 && status < 300 {
			return
		}
		if err == nil && status < 500 {
			s.warnf("webhook: the receiver refused the %s message (HTTP %d): check the plugin's settings", j.event, status)
			s.lost(j)
			return
		}
		if attempt >= len(s.retryDelays) {
			s.warnf("webhook: giving up on the %s message after %d tries: %s", j.event, attempt+1, problem(status, err))
			s.lost(j)
			return
		}
		select {
		case <-time.After(s.retryDelays[attempt]):
		case <-s.stop:
			return
		}
	}
}

func (s *Sender) lost(j job) {
	if j.event != EventPing {
		s.dropped.Add(1)
	}
}

// body encodes a message. Its events are the ones ticked when it was queued, so a question queued
// just before an admin changed them is reported with the choice it was sent under.
func (s *Sender) body(j job) ([]byte, error) {
	events := j.events
	if events == nil {
		events = s.Config().Events
	}
	if events == nil {
		events = []string{}
	}
	if j.event != EventPing {
		q := j.question
		return json.Marshal(questionMessage{
			Event: j.event, BootID: s.bootID, Seq: j.seq, QuestionID: q.ID, Title: q.Title,
			QuestionURL: q.URL, Tags: q.Tags, User: q.User, Events: events, PluginVersion: s.version,
		})
	}
	// The highest number given out so far (a question still queued can make a receiver look for a
	// lost message that is still on its way, which is harmless).
	return json.Marshal(pingMessage{
		Event: EventPing, BootID: s.bootID, LastSeq: s.seq.Load(), Enabled: s.enabled == nil || s.enabled(),
		Dropped: s.dropped.Load(), Reason: j.reason, Events: events, PluginVersion: s.version,
	})
}

func (s *Sender) post(cfg Config, event string, body []byte) (int, error) {
	req, err := http.NewRequest(http.MethodPost, cfg.URL, bytes.NewReader(body))
	if err != nil {
		return 0, err
	}
	stamp := s.now().Unix()
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "answer-webhook-plugin/"+s.version)
	req.Header.Set(EventHeader, event)
	req.Header.Set(TimestampHeader, strconv.FormatInt(stamp, 10))
	req.Header.Set(SignatureHeader, Sign(cfg.Secret, stamp, body))
	resp, err := s.client.Do(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096)) // read it, so the connection is reused
	return resp.StatusCode, nil
}

func problem(status int, err error) string {
	if err != nil {
		return err.Error()
	}
	return fmt.Sprintf("HTTP %d", status)
}

func truncate(text string, limit int) string {
	runes := []rune(text)
	if len(runes) <= limit {
		return text
	}
	return string(runes[:limit])
}

func newBootID() string {
	b := make([]byte, 8)
	if _, err := rand.Read(b); err != nil {
		return strconv.FormatInt(time.Now().UnixNano(), 36)
	}
	return hex.EncodeToString(b)
}
