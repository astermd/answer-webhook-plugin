package webhook

import (
	"errors"
	"testing"

	"github.com/apache/answer/pkg/uid"
	"github.com/apache/answer/plugin"
	answererrors "github.com/segmentfault/pacman/errors"

	"github.com/astermd/answer-webhook-plugin/hook"
)

func TestQuestionIDFromTheURL(t *testing.T) {
	long := "10010000000000042"
	cases := map[string]string{
		"http://localhost:9080/questions/" + long + "/how-do-i-connect": long,
		"http://localhost:9080/questions/" + long:                       long,
		"https://forum.example/community/questions/" + long + "/x":      long, // site under a sub-path
		"https://forum.example/questions/" + uid.EnShortID(long) + "/x": long, // short-id permalinks
		"https://forum.example/tags/questions":                          "",
		"https://forum.example/users/maria":                             "",
		"::not a url":                                                   "",
	}
	for questionURL, want := range cases {
		if got := questionID(questionURL); got != want {
			t.Errorf("questionID(%q) = %q, want %q", questionURL, got, want)
		}
	}
}

func TestThePluginListLinksToTheRepository(t *testing.T) {
	info := (&Notifier{}).Info()
	if info.Link != "https://github.com/astermd/answer-webhook-plugin" || info.SlugName != "webhook" || info.Author != "AsterMD" {
		t.Errorf("Info() = %+v", info)
	}
}

func TestAMessageBecomesAQuestion(t *testing.T) {
	q := question(plugin.NotificationMessage{
		QuestionUrl: "https://forum.example/questions/10010000000000042/x", QuestionTitle: "T",
		QuestionTags: "go, docker,,  ", TriggerUserID: "12", TriggerUserDisplayName: "Maria",
		TriggerUserUrl: "https://forum.example/users/maria",
	})
	if q.ID != "10010000000000042" || q.Title != "T" || q.URL != "https://forum.example/questions/10010000000000042/x" ||
		len(q.Tags) != 2 || q.Tags[0] != "go" || q.Tags[1] != "docker" ||
		q.User == nil || q.User.ID != "12" || q.User.DisplayName != "Maria" {
		t.Errorf("question = %+v (user %+v)", q, q.User)
	}
	if q := question(plugin.NotificationMessage{QuestionUrl: "https://forum.example/questions/1"}); q.User != nil || q.Tags != nil {
		t.Errorf("no user and no tags expected: %+v", q)
	}
}

const settingsJSON = `{"webhook_url":"http://127.0.0.1:1/hooks/x","secret":"s","receiver_user_id":"7"`

func configured(t *testing.T, events string) *Notifier {
	t.Helper()
	n := &Notifier{sender: hook.NewSender("test", nil)} // the address refuses: nothing leaves the machine
	t.Cleanup(n.sender.Stop)
	body := settingsJSON + "}"
	if events != "" {
		body = settingsJSON + `,"events":` + events + "}"
	}
	if err := n.ConfigReceiver([]byte(body)); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestOnlyNewQuestionsForTheBotAreSent(t *testing.T) {
	n := &Notifier{sender: hook.NewSender("test", nil)}
	if n.GetNewQuestionSubscribers() != nil {
		t.Fatal("subscribed before the bot's id is known")
	}
	n = configured(t, "") // no events field: the defaults (new questions, pings)
	if got := n.GetNewQuestionSubscribers(); len(got) != 1 || got[0] != "7" {
		t.Fatalf("subscribers = %v", got)
	}
	question := plugin.NotificationMessage{Type: plugin.NotificationNewQuestion, ReceiverUserID: "7",
		QuestionUrl: "http://localhost:9080/questions/10010000000000042/x"}
	n.Notify(question) // number 1
	tagFollower := question
	tagFollower.Type, tagFollower.ReceiverUserID = plugin.NotificationNewQuestionFollowedTag, "12"
	n.Notify(tagFollower) // ignored
	other := question
	other.Type = plugin.NotificationAnswerTheQuestion
	n.Notify(other) // ignored
	edited := question
	edited.Type = plugin.NotificationUpdateQuestion
	n.Notify(edited)   // ignored: edits not ticked
	n.Notify(question) // number 2
	if got := n.sender.LastSeq(); got != 2 {
		t.Errorf("numbered %d messages, want 2", got)
	}
}

func TestEachCombinationOfBoxes(t *testing.T) {
	newQ := plugin.NotificationMessage{Type: plugin.NotificationNewQuestion, ReceiverUserID: "7",
		QuestionUrl: "http://localhost:9080/questions/10010000000000042/x"}
	edited := newQ
	edited.Type = plugin.NotificationUpdateQuestion
	notTheBot := edited
	notTheBot.ReceiverUserID = "12"
	for _, c := range []struct {
		events    string
		wantNew   bool
		wantEdits bool
	}{
		{`[true,false]`, true, false},
		{`[false,true]`, false, true},
		{`[true,true]`, true, true},
		{`["1",""]`, true, false}, // a box the admin didn't touch comes back as its option's value
		{`["",true]`, false, true},
		{`[true]`, true, false},
		{`[true,false,true]`, true, false},
		{`[false,true,"1"]`, false, true},
	} {
		t.Run(c.events, func(t *testing.T) {
			n := configured(t, c.events)
			n.Notify(newQ)
			afterNew := n.sender.LastSeq()
			n.Notify(edited)
			n.Notify(notTheBot)
			afterEdit := n.sender.LastSeq() - afterNew
			if (afterNew == 1) != c.wantNew || (afterEdit == 1) != c.wantEdits || afterEdit > 1 {
				t.Errorf("sent new=%d edits=%d", afterNew, afterEdit)
			}
		})
	}
}

func TestTheFormShowsTheSavedChoice(t *testing.T) {
	for events, want := range map[string][]bool{`[false,true]`: {false, true, false}, "": {true, false, true}} {
		n := configured(t, events)
		var field plugin.ConfigField
		for _, f := range n.ConfigFields() {
			if f.Name == "events" {
				field = f
			}
		}
		values, ok := field.Value.([]bool)
		if field.Type != plugin.ConfigTypeCheckbox || !ok || len(values) != 3 || values[0] != want[0] || values[1] != want[1] || values[2] != want[2] {
			t.Fatalf("%q: events field = %+v", events, field)
		}
		for i, option := range field.Options {
			if (option.Value != "") != want[i] { // an untouched box must come back as it was
				t.Errorf("%q: option %d value %q", events, i, option.Value)
			}
		}
	}
	if values := eventsField(hook.Config{}).Value.([]bool); !values[0] || values[1] || !values[2] {
		t.Errorf("never configured: %v, want new questions and pings", values)
	}
}

func TestSettingsAreChecked(t *testing.T) {
	n := &Notifier{sender: hook.NewSender("test", nil)}
	for _, bad := range []string{
		`not json`,
		`{"webhook_url":"ftp://x","secret":"s","receiver_user_id":"7"}`,
		`{"webhook_url":"http://x","secret":"","receiver_user_id":"7"}`,
		`{"webhook_url":"http://x","secret":"s","receiver_user_id":"bot_user"}`,
		settingsJSON + `,"events":[false,false]}`, // nothing ticked
		settingsJSON + `,"events":[]}`,
		settingsJSON + `,"events":"new_question"}`,
		settingsJSON + `,"events":[false,false,true]}`, // pings only
		settingsJSON + `,"events":[true,true,true,true]}`,
	} {
		err := n.ConfigReceiver([]byte(bad))
		var shown *answererrors.Error // a plain error would reach the admin as "Unknown error"
		if !errors.As(err, &shown) || shown.Code != 400 || shown.Message == "" {
			t.Errorf("%s: got %v, want a 400 with our message", bad, err)
		}
	}
	if cfg := n.sender.Config(); cfg.URL != "" || cfg.Events != nil {
		t.Error("a refused setting was applied")
	}
}
