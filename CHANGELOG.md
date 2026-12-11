# Changelog

All notable changes to this project are documented here. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and versions follow
[Semantic Versioning](https://semver.org/).

## [Unreleased]

## [0.0.1] - 2026-12-11

First public release.

### Added

- Webhook plugin for Apache Answer 2.0.0 – 2.0.3: a signed `POST` (HMAC-SHA256, `X-Answer-Webhook-*` headers) when a question is posted or edited, and optional health pings.
- Message numbering (`boot_id`, `seq`) and drop counts, so receivers can detect lost messages.
- Retries for network errors and `5xx` responses; redirects are never followed.
- `hook.Verify` for receivers written in Go.
- Patch that makes Answer notify plugins of edited questions (a separate copy for 2.0.0).
- Docker images `ghcr.io/astermd/answer-webhook:<Answer version>-0.0.1` for Answer 2.0.0, 2.0.1, 2.0.2 and 2.0.3 (amd64, arm64): the stock Answer image with the plugin and the patch.

[Unreleased]: https://github.com/astermd/answer-webhook-plugin/compare/v0.0.1...HEAD
[0.0.1]: https://github.com/astermd/answer-webhook-plugin/releases/tag/v0.0.1
