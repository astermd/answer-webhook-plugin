package webhook

import (
	"encoding/json"
	"net/url"
	"strings"

	"github.com/apache/answer/plugin"
	answererrors "github.com/segmentfault/pacman/errors"

	"github.com/astermd/answer-webhook-plugin/hook"
	"github.com/astermd/answer-webhook-plugin/i18n"
)

// refused is a settings error Answer shows to the admin as written: Answer's own error type with
// a message (a plain error becomes "Unknown error", HTTP 500).
func refused(message string) error {
	return answererrors.BadRequest(i18n.ConfigRefused).WithMsg(message)
}

// eventOptions are the checkboxes of the "events" field, in order.
var eventOptions = []struct {
	event string
	label string
}{
	{hook.EventNewQuestion, i18n.ConfigEventsNewQuestion},
	{hook.EventQuestionEdited, i18n.ConfigEventsQuestionEdited},
	{hook.EventPing, i18n.ConfigEventsPing},
}

// defaultEvents is the choice before any settings were saved.
var defaultEvents = []string{hook.EventNewQuestion, hook.EventPing}

// settings is what Answer's Admin → Plugins form saves (field name → value, as JSON).
type settings struct {
	WebhookURL     string          `json:"webhook_url"`
	Secret         string          `json:"secret"`
	ReceiverUserID string          `json:"receiver_user_id"`
	Events         json.RawMessage `json:"events"`
}

// ConfigFields is the settings form. The secret is shown back masked: Answer stores the form as
// sent, so an empty field would lose it at the next restart.
func (n *Notifier) ConfigFields() []plugin.ConfigField {
	cfg := n.sender.Config()
	field := func(name, title, description string, input plugin.InputType, value string) plugin.ConfigField {
		return plugin.ConfigField{
			Name:        name,
			Type:        plugin.ConfigTypeInput,
			Title:       plugin.MakeTranslator(title),
			Description: plugin.MakeTranslator(description),
			Required:    true,
			UIOptions:   plugin.ConfigFieldUIOptions{InputType: input},
			Value:       value,
		}
	}
	return []plugin.ConfigField{
		field("webhook_url", i18n.ConfigWebhookURLTitle, i18n.ConfigWebhookURLDescription, plugin.InputTypeUrl, cfg.URL),
		field("secret", i18n.ConfigSecretTitle, i18n.ConfigSecretDescription, plugin.InputTypePassword, cfg.Secret),
		field("receiver_user_id", i18n.ConfigReceiverUserIDTitle, i18n.ConfigReceiverUserIDDescription, plugin.InputTypeText, cfg.ReceiverUserID),
		eventsField(cfg),
	}
}

// eventsField is the checkbox group. Answer 2.0's checkbox widget sends back its options' values
// with each clicked box replaced by true/false, so an option's value is set to its current state
// ("1" ticked, "" not): a box the admin leaves alone is then read back as it was.
func eventsField(cfg hook.Config) plugin.ConfigField {
	ticked := ticked(cfg)
	options := make([]plugin.ConfigFieldOption, len(eventOptions))
	values := make([]bool, len(eventOptions))
	for i, option := range eventOptions {
		values[i] = ticked[option.event]
		state := ""
		if values[i] {
			state = "1"
		}
		options[i] = plugin.ConfigFieldOption{Label: plugin.MakeTranslator(option.label), Value: state}
	}
	return plugin.ConfigField{
		Name:        "events",
		Type:        plugin.ConfigTypeCheckbox,
		Title:       plugin.MakeTranslator(i18n.ConfigEventsTitle),
		Description: plugin.MakeTranslator(i18n.ConfigEventsDescription),
		Value:       values,
		Options:     options,
	}
}

// ticked is the current choice; before any settings were saved, defaultEvents.
func ticked(cfg hook.Config) map[string]bool {
	events := cfg.Events
	if events == nil {
		events = defaultEvents
	}
	set := map[string]bool{}
	for _, e := range events {
		set[e] = true
	}
	return set
}

// ConfigReceiver gets the saved settings when Answer starts and each time an admin saves them. An
// error is shown to the admin and nothing changes.
func (n *Notifier) ConfigReceiver(config []byte) error {
	var s settings
	if err := json.Unmarshal(config, &s); err != nil {
		return refused("the settings couldn't be read")
	}
	events, err := parseEvents(s.Events)
	if err != nil {
		return err
	}
	cfg := hook.Config{
		URL:            strings.TrimSpace(s.WebhookURL),
		Secret:         strings.TrimSpace(s.Secret),
		ReceiverUserID: strings.TrimSpace(s.ReceiverUserID),
		Events:         events,
	}
	if err := check(cfg); err != nil {
		return err
	}
	n.sender.Configure(cfg)
	return nil
}

// parseEvents reads the checkbox group: one entry per option, in order, true/false or the option's
// value ("1" ticked, "" not). No field at all = defaultEvents.
func parseEvents(raw json.RawMessage) ([]string, error) {
	if len(raw) == 0 || string(raw) == "null" {
		return append([]string{}, defaultEvents...), nil
	}
	var boxes []any
	if err := json.Unmarshal(raw, &boxes); err != nil || len(boxes) > len(eventOptions) {
		return nil, refused("the event choice couldn't be read: tick the events again and save")
	}
	events := []string{}
	for i, box := range boxes {
		if isTicked(box) {
			events = append(events, eventOptions[i].event)
		}
	}
	return events, nil
}

func isTicked(box any) bool {
	switch v := box.(type) {
	case bool:
		return v
	case string:
		return v != "" && v != "0" && v != "false"
	case float64:
		return v != 0
	}
	return false
}

func check(cfg hook.Config) error {
	u, err := url.Parse(cfg.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return refused("enter the webhook URL (http:// or https://)")
	}
	if cfg.Secret == "" {
		return refused("enter the signing secret your receiver uses")
	}
	if cfg.ReceiverUserID == "" || strings.Trim(cfg.ReceiverUserID, "0123456789") != "" {
		return refused("enter the receiver user's numeric ID")
	}
	if !cfg.Sends(hook.EventNewQuestion) && !cfg.Sends(hook.EventQuestionEdited) {
		return refused("tick at least one question event (to stop sending questions, disable this plugin)")
	}
	return nil
}
