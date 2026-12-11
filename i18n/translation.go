// Package i18n holds the translation keys of the plugin's labels; the texts are in the yaml files,
// which `answer build` merges into Answer's own (under "plugin.webhook").
package i18n

const (
	InfoName        = "plugin.webhook.backend.info.name"
	InfoDescription = "plugin.webhook.backend.info.description"

	ConfigWebhookURLTitle           = "plugin.webhook.backend.config.webhook_url.title"
	ConfigWebhookURLDescription     = "plugin.webhook.backend.config.webhook_url.description"
	ConfigSecretTitle               = "plugin.webhook.backend.config.secret.title"
	ConfigSecretDescription         = "plugin.webhook.backend.config.secret.description"
	ConfigReceiverUserIDTitle       = "plugin.webhook.backend.config.receiver_user_id.title"
	ConfigReceiverUserIDDescription = "plugin.webhook.backend.config.receiver_user_id.description"
	ConfigEventsTitle               = "plugin.webhook.backend.config.events.title"
	ConfigEventsDescription         = "plugin.webhook.backend.config.events.description"
	ConfigEventsNewQuestion         = "plugin.webhook.backend.config.events.new_question"
	ConfigEventsQuestionEdited      = "plugin.webhook.backend.config.events.question_edited"
	ConfigEventsPing                = "plugin.webhook.backend.config.events.ping"
	ConfigRefused                   = "plugin.webhook.config_refused"
)
