# Security policy

## Reporting a vulnerability

Please **don't** report security problems in public issues.

Use GitHub's private reporting instead: on this repository, go to **Security → Report a vulnerability**. We'll acknowledge your report within a few working days and keep you updated until it's fixed.

## Supported versions

Only the latest release receives security fixes.

## Scope notes

- The webhook URL and the signing secret are set by Answer administrators. The plugin doesn't follow redirects, and it sends nothing until an admin configures it.
- Receivers must verify the signature and the timestamp (see the README) and should treat the body as a notification, re-reading anything they act on from Answer.
