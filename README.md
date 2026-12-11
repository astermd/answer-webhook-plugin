# Webhook plugin for Apache Answer

[![CI](https://github.com/astermd/answer-webhook-plugin/actions/workflows/ci.yml/badge.svg)](https://github.com/astermd/answer-webhook-plugin/actions/workflows/ci.yml)
[![Release](https://img.shields.io/github/v/release/astermd/answer-webhook-plugin)](https://github.com/astermd/answer-webhook-plugin/releases)
[![License](https://img.shields.io/badge/license-Apache--2.0-blue)](LICENSE)

A plugin for [Apache Answer](https://answer.apache.org/) that sends a **signed webhook** (an HTTP `POST` with a JSON body) the moment a question is **posted** or **edited**.

Answer ships notification plugins for Slack, DingTalk, Lark and WeCom, but nothing that lets *your own* service react to new questions. With this plugin you can:

- answer questions automatically with an AI or RAG service,
- open a ticket, page the on-call engineer or post to any chat tool through n8n, Zapier or Make,
- update a search index, a dashboard or an analytics pipeline.

Built and maintained by [AsterMD](https://www.astermd.com/).

## Contents

- [Features](#features)
- [Quick start](#quick-start)
- [Set it up](#set-it-up)
- [What your endpoint receives](#what-your-endpoint-receives)
- [Verify the signature](#verify-the-signature)
- [Delivery](#delivery)
- [Edited questions need a patched Answer](#edited-questions-need-a-patched-answer)
- [Add the plugin to your own Answer build](#add-the-plugin-to-your-own-answer-build)
- [Development](#development)
- [Compatibility](#compatibility)

## Features

- **Events:** a new question is posted, a question is edited, and an optional health ping. You choose which ones in the admin panel.
- **Signed:** every request carries an HMAC-SHA256 signature and a timestamp, so your endpoint can reject forged or replayed requests.
- **Never slows the forum down:** messages go through an in-memory queue and are delivered in order by a single background worker.
- **Retries:** network errors and `5xx` responses are retried twice (after 2 s and 10 s).
- **Loss detection:** messages are numbered (`boot_id` + `seq`), and pings report the number of dropped messages. Your receiver can tell when it missed something and catch up.
- **Small:** written in Go with no dependencies beyond Answer itself. The sending code is tested on its own, with the race detector on.

## Quick start

The image is the official `apache/answer` image with the plugin compiled in (and the [edit patch](#edited-questions-need-a-patched-answer) applied). Everything else is the same: the entrypoint, the `/data` volume, the settings, and Answer's four stock plugins. There is one image per supported Answer release.

```bash
docker run -d --name answer -p 9080:80 -v answer-data:/data ghcr.io/astermd/answer-webhook:2.0.3-0.0.1
```

Open <http://localhost:9080> and install Answer as usual.

**Image tags** (amd64 and arm64):

| Tag | Meaning |
|---|---|
| `2.0.3-0.0.1` | Answer 2.0.3 with plugin 0.0.1. Pin this form in production. |
| `2.0.3` | Answer 2.0.3 with the newest plugin release. |
| `latest` | The newest supported Answer with the newest plugin. |

The same tags exist for every supported Answer release; see [Compatibility](#compatibility).

**Already running `apache/answer`?** Use the tag with **the same Answer version** as your site, for example `2.0.0-0.0.1` for a 2.0.0 site. Stop the container and start this image with the same `/data` volume. With the same Answer version there's no database migration, so the stock image still works as a rollback. Back up `/data` first anyway.

A tag with a *newer* Answer version upgrades your database on start (the stock entrypoint runs `answer upgrade`), just like moving to a newer official image. That's fine if you mean to upgrade Answer, but it's one-way.

**Using other plugins too?** Our image contains Answer's stock plugins plus this one. If your site runs a custom build with extra plugins, don't switch images: [add this plugin to your own build](#add-the-plugin-to-your-own-answer-build) instead.

## Set it up

1. **Create a receiver user.** Sign up a normal user that will never ask questions, for example `webhook-bot`. Answer delivers question events to plugins *through a user*, and it leaves out questions that user posts itself. Get the user's numeric ID:

   ```bash
   curl -s 'http://localhost:9080/answer/api/v1/personal/user/info?username=webhook-bot' | jq -r .data.id
   ```

   If your site requires login, add `-H "Authorization: <access token>"`. Get the token from `POST /answer/api/v1/user/login/email` with `{"e_mail": "...", "pass": "..."}`; it's in `.data.access_token`.

2. **Enable the plugin.** In Answer, go to **Admin → Plugins → Installed plugins**, enable **Webhook**, then open its settings:

   | Setting | Value |
   |---|---|
   | Webhook URL | Your endpoint, `http://` or `https://`. |
   | Signing secret | A long random string that your endpoint also knows, for example from `openssl rand -hex 32`. |
   | Receiver user ID | The ID from step 1. |
   | Send a webhook when | Tick *A new question is posted*, *A question is edited*, or both. Optionally tick the ping. |

3. **Save.** If pings are ticked, your endpoint gets a `ping` right away. That's a quick way to check that the URL and the secret are right. If nothing arrives, look for lines starting with `webhook:` in Answer's log.

Answer stores the settings under the plugin's slug name, `webhook`. Rebuilding or upgrading the image keeps them.

## What your endpoint receives

Every request is a `POST` with these headers:

| Header | Value |
|---|---|
| `Content-Type` | `application/json` |
| `User-Agent` | `answer-webhook-plugin/<plugin version>` |
| `X-Answer-Webhook-Event` | `new_question`, `question_edited` or `ping` |
| `X-Answer-Webhook-Timestamp` | Unix time in seconds |
| `X-Answer-Webhook-Signature` | `v1=<hex HMAC-SHA256>` (see [Verify the signature](#verify-the-signature)) |

### `new_question` and `question_edited`

```json
{
  "event": "new_question",
  "boot_id": "3f9c2a7d1b6e4c08",
  "seq": 42,
  "question_id": "10010000000000042",
  "title": "How do I reset my password?",
  "question_url": "https://forum.example.com/questions/10010000000000042/how-do-i-reset-my-password",
  "tags": ["account", "login"],
  "user": {
    "id": "12",
    "display_name": "Maria",
    "url": "https://forum.example.com/users/maria"
  },
  "events": ["new_question", "question_edited", "ping"],
  "plugin_version": "0.0.1"
}
```

| Field | Meaning |
|---|---|
| `boot_id`, `seq` | Message number. `seq` starts at 1 each time Answer starts, and a new start gets a new `boot_id`. New and edited questions share one numbering. |
| `question_id` | Answer's question ID. |
| `title` | The question's title. |
| `question_url` | The question's page. |
| `tags` | The question's tags. New questions only, because Answer sends no tags with edits. Left out when there are none. |
| `user` | Who posted or edited the question. Left out for actions without a user. |
| `events` | The events ticked in the settings when the message was sent. |
| `plugin_version` | The plugin's version. |

The body is a **notification**, not a copy of the question. It doesn't include the question's text. If you need the text, the latest version or the answers, read the question from Answer by its `question_id`.

### `ping`

Sent only if the ping box is ticked. It's sent when Answer starts, when an admin saves the settings, and after 5 minutes without any other message. Pings continue while the plugin is disabled in the admin panel, with `"enabled": false`, so your receiver knows why no questions arrive. Untick the ping box to stop them.

```json
{
  "event": "ping",
  "boot_id": "3f9c2a7d1b6e4c08",
  "last_seq": 42,
  "enabled": true,
  "dropped": 0,
  "reason": "quiet",
  "events": ["new_question", "ping"],
  "plugin_version": "0.0.1"
}
```

| Field | Meaning |
|---|---|
| `last_seq` | The highest `seq` given out so far. If it's higher than the last one you received, a message was lost (or is still on its way). |
| `dropped` | Messages since this start that were never delivered: the queue was full, the receiver refused them, or every retry failed. |
| `enabled` | Whether the plugin is switched on in Answer's admin panel. |
| `reason` | `boot` (the first settings since Answer started: at start-up, or the first save on a new site), `config_saved` (a later save) or `quiet`. |

New fields may be added in later versions, so ignore fields you don't know.

## Verify the signature

The signature is `v1=` followed by the hex HMAC-SHA256 of `<timestamp>.<raw body>`, keyed with the signing secret.

1. Use the **raw** request body, exactly as received, before any JSON parsing.
2. Reject timestamps more than 5 minutes away from your clock.
3. Compare in constant time.

**Test values:** the secret `example-secret`, the timestamp `1764500000` and the body `{"event":"ping","boot_id":"b1","last_seq":0}` give this signature:

```
v1=e65e447e0eff7412d52175554aa2144b9fb094bdd87d67a44a1a9f7759e92945
```

### Python

```python
import hashlib, hmac, time

def verify(secret: str, timestamp: str, body: bytes, signature: str, tolerance: int = 300) -> bool:
    try:
        if abs(time.time() - int(timestamp)) > tolerance:
            return False
    except (TypeError, ValueError):
        return False
    expected = "v1=" + hmac.new(secret.encode(), timestamp.encode() + b"." + body, hashlib.sha256).hexdigest()
    return hmac.compare_digest(expected, signature or "")
```

### Node.js

```js
const crypto = require("node:crypto");

function verify(secret, timestamp, rawBody, signature, toleranceSec = 300) {
  const ts = Number(timestamp);
  if (!Number.isInteger(ts) || Math.abs(Date.now() / 1000 - ts) > toleranceSec) return false;
  const expected = "v1=" + crypto.createHmac("sha256", secret).update(`${timestamp}.`).update(rawBody).digest("hex");
  const a = Buffer.from(expected);
  const b = Buffer.from(signature || "");
  return a.length === b.length && crypto.timingSafeEqual(a, b);
}
```

### Go

```go
import "github.com/astermd/answer-webhook-plugin/hook"

err := hook.Verify(secret,
	r.Header.Get(hook.TimestampHeader), r.Header.Get(hook.SignatureHeader),
	body, hook.DefaultTolerance)
```

## Delivery

- **Success:** any `2xx`. Answer within 5 seconds: if you have slow work to do, queue it and reply `202 Accepted`.
- **Retried:** network errors, timeouts and `5xx` responses. There are 3 tries in all, 2 s and 10 s apart.
- **Final, never retried:** any other status, including `3xx` (redirects are not followed), `401` and `400`. The plugin logs it in Answer's log, and a question message counts as dropped.
- **Order:** one message at a time, in order.
- **Queue:** up to 256 messages wait in memory. Messages still queued when Answer stops are lost; the next `boot_id` and pings let your receiver notice.
- **Duplicates are possible:** if your endpoint handles a message but replies too late, the retry delivers it again. Treat `(boot_id, seq)` as a delivery ID and ignore repeats.

## Edited questions need a patched Answer

Answer has a notification type for edited questions, but never sends it to plugins. [`patches/question-edited-notify.patch`](patches/question-edited-notify.patch) adds that (Answer 2.0.0 uses its own copy in [`patches/2.0.0/`](patches/2.0.0/), because that release's source differs slightly). It sends a notification in the background whenever an edit is saved: a direct edit, or a queued edit once a moderator approves it. It changes no database table and nothing users see.

The Docker image includes the patch. If you build Answer without it, new questions still work and the *A question is edited* box does nothing.

We'd like this to be part of Answer itself. Until then, the patch is kept here and checked against Answer's source on every CI run.

## Add the plugin to your own Answer build

Answer isn't like WordPress or npm, where plugins are loaded at runtime: plugins are Go packages compiled into the `answer` binary with [`answer build`](https://answer.apache.org/docs/plugins/). If you already build your own image with other plugins, add this one to the list:

```bash
answer build \
  --with github.com/apache/answer-plugins/connector-basic@v1.2.12 \
  --with github.com/astermd/answer-webhook-plugin@v0.0.1 \
  --output ./new_answer
```

`answer build` keeps **only** the plugins it's given, so list every plugin you want, including the stock ones (see the [`Dockerfile`](Dockerfile)). For edited questions, build Answer from source with the patch applied, as the `Dockerfile` does. The plugin works with any supported Answer release: it requires only Answer 2.0.0, so it never pulls a newer Answer into your build.

To build this repository's image yourself:

```bash
git clone --branch v0.0.1 https://github.com/astermd/answer-webhook-plugin.git
docker build --build-arg ANSWER_VERSION=2.0.3 -t answer-webhook:2.0.3-0.0.1 answer-webhook-plugin
docker run --rm --entrypoint answer answer-webhook:2.0.3-0.0.1 plugin   # lists webhook[0.0.1]
```

The build takes about 6 minutes because it also rebuilds Answer's web UI.

## Development

| Path | What it is |
|---|---|
| `plugin.go`, `config.go` | The plugin: Answer's notification and settings interfaces. |
| `hook/` | Signing, numbering, the queue, retries and pings. It doesn't import Answer, so it's tested on its own. |
| `i18n/` | The admin panel's labels. |
| `patches/` | The patch that makes Answer notify plugins of edited questions. |
| `Dockerfile` | The Answer image with the plugin. |

Run the checks that CI runs, with Go 1.25 or later:

```bash
gofmt -l .        # prints nothing when every file is formatted
go vet ./...
go test -race ./...
```

No Go installed? Use Docker:

```bash
docker run --rm -v "$PWD:/src" -w /src golang:1.25-alpine \
  sh -c 'apk add --no-cache build-base >/dev/null && gofmt -l . && go vet ./... && CGO_ENABLED=1 go test -race ./...'
```

See [CONTRIBUTING.md](CONTRIBUTING.md) for how changes and releases work.

## Compatibility

| Plugin | Answer | Image tags |
|---|---|---|
| 0.0.1 | 2.0.0, 2.0.1, 2.0.2, 2.0.3 | `2.0.0-0.0.1`, `2.0.1-0.0.1`, `2.0.2-0.0.1`, `2.0.3-0.0.1` |

Every supported Answer release is built and its patch checked on every CI run. Answer 1.x is not supported.

## Security

Please report vulnerabilities privately, as described in [SECURITY.md](SECURITY.md).

## License

[Apache License 2.0](LICENSE). Apache Answer is a project of the Apache Software Foundation; this plugin is not affiliated with or endorsed by it.

---

Made by [AsterMD](https://www.astermd.com/).
