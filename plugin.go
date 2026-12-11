// Package webhook is a notification plugin for Apache Answer that sends a signed webhook (an HTTP
// POST with a JSON body) the moment a question is posted or edited, for the events the admin
// ticked. Edits need Answer built with patches/ (stock Answer never notifies plugins of them).
// Compiled into Answer with `answer build --with github.com/astermd/answer-webhook-plugin`.
package webhook

import (
	"net/url"
	"strings"

	"github.com/apache/answer/pkg/uid"
	"github.com/apache/answer/plugin"
	"github.com/segmentfault/pacman/log"

	"github.com/astermd/answer-webhook-plugin/hook"
	"github.com/astermd/answer-webhook-plugin/i18n"
)

const (
	SlugName = "webhook"
	Version  = "0.0.1"
	Link     = "https://github.com/astermd/answer-webhook-plugin"
	Author   = "AsterMD"
)

// Notifier implements Answer's plugin.Notification and plugin.Config.
type Notifier struct {
	sender *hook.Sender
}

func init() {
	sender := hook.NewSender(Version, func() bool { return plugin.StatusManager.IsEnabled(SlugName) })
	sender.SetLogger(log.Infof, log.Warnf)
	plugin.Register(&Notifier{sender: sender})
}

// Info is what Answer's Admin → Plugins list shows; the name links to the plugin's repository.
func (n *Notifier) Info() plugin.Info {
	return plugin.Info{
		Name:        plugin.MakeTranslator(i18n.InfoName),
		SlugName:    SlugName,
		Description: plugin.MakeTranslator(i18n.InfoDescription),
		Author:      Author,
		Version:     Version,
		Link:        Link,
	}
}

// GetNewQuestionSubscribers makes the receiver user the one subscriber of new (and, with the patch,
// edited) questions, so Notify runs once per question. It must be a real user id: Answer looks
// subscribers up in its database, and leaves out the question's own author.
func (n *Notifier) GetNewQuestionSubscribers() []string {
	if receiver := n.sender.Config().ReceiverUserID; receiver != "" {
		return []string{receiver}
	}
	return nil
}

// Notify runs on Answer's only notification worker, so it must return at once: Question never
// blocks. Only the ticked events addressed to the receiver user are sent (and numbered); tag
// followers and every other notification are ignored.
func (n *Notifier) Notify(msg plugin.NotificationMessage) {
	cfg := n.sender.Config()
	if cfg.ReceiverUserID == "" || msg.ReceiverUserID != cfg.ReceiverUserID {
		return
	}
	var event string
	switch msg.Type {
	case plugin.NotificationNewQuestion:
		event = hook.EventNewQuestion
	case plugin.NotificationUpdateQuestion:
		event = hook.EventQuestionEdited
	default:
		return
	}
	if cfg.Sends(event) {
		n.sender.Question(event, question(msg))
	}
}

func question(msg plugin.NotificationMessage) hook.Question {
	q := hook.Question{
		ID:    questionID(msg.QuestionUrl),
		Title: msg.QuestionTitle,
		URL:   msg.QuestionUrl,
		Tags:  splitTags(msg.QuestionTags),
	}
	if msg.TriggerUserID != "" {
		q.User = &hook.User{ID: msg.TriggerUserID, DisplayName: msg.TriggerUserDisplayName, URL: msg.TriggerUserUrl}
	}
	return q
}

// splitTags reads Answer's comma-separated tag list; nil if there are none.
func splitTags(list string) []string {
	var tags []string
	for _, tag := range strings.Split(list, ",") {
		if tag = strings.TrimSpace(tag); tag != "" {
			tags = append(tags, tag)
		}
	}
	return tags
}

// questionID takes the id from ".../questions/<id>[/<title>]": long or short form (the site's
// permalink setting), the site possibly under a sub-path. "" if there's none.
func questionID(questionURL string) string {
	u, err := url.Parse(questionURL)
	if err != nil {
		return ""
	}
	parts := strings.Split(strings.Trim(u.Path, "/"), "/")
	for i := 0; i+1 < len(parts); i++ {
		if parts[i] != "questions" || parts[i+1] == "" {
			continue
		}
		id := uid.DeShortID(parts[i+1])
		if id == "0" || strings.Trim(id, "0123456789") != "" {
			return ""
		}
		return id
	}
	return ""
}
