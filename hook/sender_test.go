package hook

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

var newOnly = []string{EventNewQuestion, EventPing} // new questions, with pings

type received struct {
	header http.Header
	body   []byte
}

// newServer records every request and answers with the next status in statuses (then 202).
func newServer(t *testing.T, statuses ...int) (*httptest.Server, chan received) {
	t.Helper()
	got := make(chan received, 64)
	var mu sync.Mutex
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		got <- received{r.Header.Clone(), body}
		mu.Lock()
		status := http.StatusAccepted
		if len(statuses) > 0 {
			status, statuses = statuses[0], statuses[1:]
		}
		mu.Unlock()
		if status == http.StatusFound {
			w.Header().Set("Location", "http://169.254.169.254/latest/meta-data")
		}
		w.WriteHeader(status)
	}))
	t.Cleanup(srv.Close)
	return srv, got
}

func newTestSender(t *testing.T) *Sender {
	t.Helper()
	s := NewSender("test", func() bool { return true })
	s.retryDelays = []time.Duration{time.Millisecond, time.Millisecond}
	t.Cleanup(s.Stop)
	return s
}

func next(t *testing.T, got chan received) received {
	t.Helper()
	select {
	case r := <-got:
		return r
	case <-time.After(3 * time.Second):
		t.Fatal("no request arrived")
		return received{}
	}
}

func nothingMore(t *testing.T, got chan received) {
	t.Helper()
	select {
	case r := <-got:
		t.Fatalf("unexpected request: %s", r.body)
	case <-time.After(100 * time.Millisecond):
	}
}

func decode[T any](t *testing.T, r received) T {
	t.Helper()
	var v T
	if err := json.Unmarshal(r.body, &v); err != nil {
		t.Fatalf("not JSON: %s", r.body)
	}
	return v
}

func eventually(t *testing.T, what string, ok func() bool) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for !ok() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func TestConfigurePingsThenQuestionsGoOutSignedAndNumbered(t *testing.T) {
	srv, got := newServer(t)
	s := newTestSender(t)
	s.Configure(Config{URL: srv.URL, Secret: "s3cret", ReceiverUserID: "7", Events: newOnly})

	first := next(t, got)
	stamp, err := strconv.ParseInt(first.header.Get(TimestampHeader), 10, 64)
	if err != nil || first.header.Get(SignatureHeader) != Sign("s3cret", stamp, first.body) {
		t.Fatalf("bad signature headers: %v", first.header)
	}
	want := pingMessage{Event: EventPing, BootID: s.bootID, Enabled: true, Reason: PingBoot, Events: newOnly,
		PluginVersion: "test"}
	if ping := decode[pingMessage](t, first); !reflect.DeepEqual(ping, want) {
		t.Errorf("boot ping = %+v, want %+v", ping, want)
	}

	s.Question(EventNewQuestion, Question{ID: "10010000000000042", Title: "How do I connect?"})
	s.Question(EventNewQuestion, Question{ID: "10010000000000043", Title: "And then?"})
	for i, id := range []string{"10010000000000042", "10010000000000043"} {
		q := decode[questionMessage](t, next(t, got))
		if q.Event != EventNewQuestion || q.Seq != int64(i+1) || q.QuestionID != id || q.BootID != s.bootID ||
			!reflect.DeepEqual(q.Events, newOnly) {
			t.Errorf("question message %d = %+v", i+1, q)
		}
	}

	s.Configure(Config{URL: srv.URL, Secret: "s3cret", ReceiverUserID: "7", Events: newOnly}) // an admin saved the settings
	if ping := decode[pingMessage](t, next(t, got)); ping.Reason != PingConfigSaved || ping.LastSeq != 2 {
		t.Errorf("saved-settings ping = %+v", ping)
	}
}

func TestEditsAreNumberedWithNewQuestionsAndCarryTheTickedEvents(t *testing.T) {
	srv, got := newServer(t)
	s := newTestSender(t)
	both := []string{EventNewQuestion, EventQuestionEdited, EventPing}
	s.Configure(Config{URL: srv.URL, Secret: "s", ReceiverUserID: "7", Events: both})
	next(t, got) // boot ping
	s.Question(EventNewQuestion, Question{ID: "10010000000000042", Title: "Q"})
	s.Question(EventQuestionEdited, Question{ID: "10010000000000040", Title: "Older Q, edited"})
	for i, want := range []questionMessage{
		{Event: EventNewQuestion, Seq: 1, QuestionID: "10010000000000042"},
		{Event: EventQuestionEdited, Seq: 2, QuestionID: "10010000000000040"},
	} {
		q := decode[questionMessage](t, next(t, got))
		if q.Event != want.Event || q.Seq != want.Seq || q.QuestionID != want.QuestionID || !reflect.DeepEqual(q.Events, both) {
			t.Errorf("message %d = %+v", i+1, q)
		}
	}
}

func TestAQuestionKeepsTheEventsItWasQueuedUnder(t *testing.T) {
	srv, got := newServer(t)
	s := newTestSender(t)
	both := []string{EventNewQuestion, EventQuestionEdited, EventPing}
	s.mu.Lock()
	s.cfg = Config{URL: srv.URL, Secret: "s", ReceiverUserID: "7", Events: both}
	s.mu.Unlock()
	s.Question(EventNewQuestion, Question{ID: "10010000000000042", Title: "Q"}) // queued, not yet sent (not started)
	s.Configure(Config{URL: srv.URL, Secret: "s", ReceiverUserID: "7", Events: []string{EventQuestionEdited, EventPing}})
	q := decode[questionMessage](t, next(t, got))
	if !reflect.DeepEqual(q.Events, both) {
		t.Errorf("the question was reported with %v, want the events it was sent under", q.Events)
	}
	if ping := decode[pingMessage](t, next(t, got)); !reflect.DeepEqual(ping.Events, []string{EventQuestionEdited, EventPing}) {
		t.Errorf("the ping after the change reports %v", ping.Events)
	}
}

func TestEventsAreNeverNull(t *testing.T) {
	srv, got := newServer(t)
	s := newTestSender(t)
	s.Configure(Config{URL: srv.URL, Secret: "s"}) // nothing ticked (the plugin refuses that; still never null)
	s.Question(EventNewQuestion, Question{ID: "10010000000000042"})
	if r := next(t, got); !strings.Contains(string(r.body), `"events":[]`) {
		t.Errorf("events not an empty list: %s", r.body)
	}
}

func TestNoPingsUnlessTicked(t *testing.T) {
	srv, got := newServer(t)
	s := newTestSender(t)
	s.quiet = 20 * time.Millisecond
	s.Configure(Config{URL: srv.URL, Secret: "s", Events: []string{EventNewQuestion}})
	nothingMore(t, got) // no boot ping, no quiet ping
	s.Question(EventNewQuestion, Question{ID: "10010000000000042"})
	if r := next(t, got); r.header.Get(EventHeader) != EventNewQuestion {
		t.Errorf("event header = %q", r.header.Get(EventHeader))
	}
	nothingMore(t, got)
}

func TestAQuestionCarriesItsURLTagsAndUser(t *testing.T) {
	srv, got := newServer(t)
	s := newTestSender(t)
	s.Configure(Config{URL: srv.URL, Secret: "s", Events: []string{EventNewQuestion}})
	user := &User{ID: "12", DisplayName: "Maria", URL: "https://forum.example/users/maria"}
	tags := make([]string, maxTags+3)
	for i := range tags {
		tags[i] = "t" + strconv.Itoa(i)
	}
	s.Question(EventNewQuestion, Question{ID: "10010000000000042", Title: "Q",
		URL: "https://forum.example/questions/10010000000000042/q", Tags: tags, User: user})
	r := next(t, got)
	q := decode[questionMessage](t, r)
	if q.QuestionURL != "https://forum.example/questions/10010000000000042/q" || len(q.Tags) != maxTags ||
		!reflect.DeepEqual(q.User, user) || r.header.Get("User-Agent") != "answer-webhook-plugin/test" {
		t.Errorf("message = %+v, headers %v", q, r.header)
	}
	s.Question(EventNewQuestion, Question{ID: "10010000000000043"}) // a system action: no user, no tags
	if body := string(next(t, got).body); strings.Contains(body, `"user"`) || strings.Contains(body, `"tags"`) {
		t.Errorf("empty optional fields were sent: %s", body)
	}
}

func TestTheQueueNeverBlocks(t *testing.T) {
	s := newTestSender(t) // never started: nothing takes jobs off the queue
	done := make(chan struct{})
	go func() {
		for i := 0; i < QueueSize+5; i++ {
			s.Question(EventNewQuestion, Question{ID: "10010000000000042", Title: "Q"})
		}
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("Question blocked on a full queue")
	}
	if s.dropped.Load() != 5 || s.seq.Load() != QueueSize+5 {
		t.Errorf("dropped %d, seq %d", s.dropped.Load(), s.seq.Load())
	}
}

func TestServerErrorsAreRetried(t *testing.T) {
	srv, got := newServer(t, http.StatusInternalServerError, http.StatusServiceUnavailable) // then 202
	s := newTestSender(t)
	s.Configure(Config{URL: srv.URL, Secret: "s", Events: newOnly})
	for range 3 { // the boot ping: 500, 503, 202
		if ping := decode[pingMessage](t, next(t, got)); ping.Reason != PingBoot {
			t.Fatalf("expected the boot ping again, got %+v", ping)
		}
	}
	nothingMore(t, got)
}

func TestARefusalIsFinalAndCountsTheQuestionAsDropped(t *testing.T) {
	for _, status := range []int{http.StatusUnauthorized, http.StatusBadRequest, http.StatusRequestEntityTooLarge,
		http.StatusFound} {
		t.Run(http.StatusText(status), func(t *testing.T) {
			srv, got := newServer(t, http.StatusAccepted, status)
			s := newTestSender(t)
			s.Configure(Config{URL: srv.URL, Secret: "s", Events: newOnly})
			next(t, got) // boot ping
			s.Question(EventNewQuestion, Question{ID: "10010000000000042", Title: "Q"})
			next(t, got) // refused once, never retried (a redirect isn't followed either)
			eventually(t, "the drop", func() bool { return s.dropped.Load() == 1 })
			nothingMore(t, got)
		})
	}
}

func TestGivingUpCountsADropThatTheNextPingReports(t *testing.T) {
	srv, got := newServer(t, http.StatusAccepted, 500, 500, 500)
	s := newTestSender(t)
	s.Configure(Config{URL: srv.URL, Secret: "s", Events: newOnly})
	next(t, got) // boot ping
	s.Question(EventNewQuestion, Question{ID: "10010000000000042", Title: "Q"})
	for range 3 {
		next(t, got) // three tries
	}
	eventually(t, "the drop", func() bool { return s.dropped.Load() == 1 })
	s.Configure(Config{URL: srv.URL, Secret: "s", Events: newOnly})
	if ping := decode[pingMessage](t, next(t, got)); ping.Dropped != 1 || ping.LastSeq != 1 {
		t.Errorf("ping after the drop = %+v", ping)
	}
}

func TestAPingAfterAQuietSpell(t *testing.T) {
	srv, got := newServer(t)
	s := newTestSender(t)
	s.quiet = 50 * time.Millisecond
	s.Configure(Config{URL: srv.URL, Secret: "s", Events: newOnly})
	next(t, got) // boot ping
	if ping := decode[pingMessage](t, next(t, got)); ping.Reason != PingQuiet {
		t.Errorf("expected a quiet ping, got %+v", ping)
	}
}

func TestQuestionsThatCantBeSentAreDropped(t *testing.T) {
	s := newTestSender(t)
	s.Question(EventNewQuestion, Question{ID: "", Title: "No id in the URL"})
	if s.dropped.Load() != 1 || s.seq.Load() != 1 {
		t.Errorf("no id: dropped %d, seq %d", s.dropped.Load(), s.seq.Load())
	}
	s.Configure(Config{}) // no address or secret yet
	s.Question(EventNewQuestion, Question{ID: "10010000000000042", Title: "Q"})
	eventually(t, "the drop", func() bool { return s.dropped.Load() == 2 })
}

func TestLongTitlesAreCutByCharacters(t *testing.T) {
	long := strings.Repeat("é", 300)
	if got := truncate(long, maxTitleRunes); len([]rune(got)) != maxTitleRunes || !strings.HasPrefix(long, got) {
		t.Errorf("truncate gave %d characters", len([]rune(got)))
	}
	if truncate("short", maxTitleRunes) != "short" {
		t.Error("a short title changed")
	}
}
