# Apache Answer with the webhook plugin compiled in.
#   docker build -t answer-webhook:local .                                  # Answer 2.0.3
#   docker build --build-arg ANSWER_VERSION=2.0.0 -t answer-webhook:2.0.0 .  # any supported 2.0.x
# `answer build` compiles in ONLY the plugins listed, so the stock image's four are listed again,
# pinned to the versions it ships. Answer itself is built from its source at the same tag with
# patches/ applied (question edits reach notification plugins): patches/<version>/ if that folder
# exists (an Answer release whose source differs), else patches/*.patch. `git apply --check` stops
# the build if a patch no longer fits. The supported versions are listed in .github/workflows/.
ARG ANSWER_VERSION=2.0.3

FROM apache/answer:${ANSWER_VERSION} AS stock

# Go 1.25: what Answer 2.0.3 needs. pnpm: the version Answer's UI pins (the build recompiles the UI).
FROM golang:1.25-alpine AS build
ARG ANSWER_VERSION
RUN apk add --no-cache build-base git bash nodejs npm && npm install -g pnpm@9.7.0
COPY --from=stock /usr/bin/answer /usr/bin/answer
COPY patches /patches
RUN git clone --quiet --depth 1 --branch "v${ANSWER_VERSION}" https://github.com/apache/answer /answer-src \
 && cd /answer-src \
 && dir=/patches; if [ -d "/patches/${ANSWER_VERSION}" ]; then dir="/patches/${ANSWER_VERSION}"; fi \
 && for p in "$dir"/*.patch; do echo "applying $p"; git apply --check "$p" && git apply "$p" || exit 1; done
# The plugin is this repository's root (Go ignores the non-Go files; .dockerignore keeps the rest out).
# "@v0.0.0=<folder>": build from that folder; the placeholder version is needed by answer 2.0.0's build tool.
COPY . /plugins/answer-webhook-plugin
RUN ANSWER_MODULE=/answer-src answer build \
      --with github.com/apache/answer-plugins/connector-basic@v1.2.12 \
      --with github.com/apache/answer-plugins/reviewer-basic@v1.0.8 \
      --with github.com/apache/answer-plugins/captcha-basic@v1.0.6 \
      --with github.com/apache/answer-plugins/quick-links@v1.0.3 \
      --with github.com/astermd/answer-webhook-plugin@v0.0.0=/plugins/answer-webhook-plugin \
      --output /usr/bin/new_answer \
 && /usr/bin/new_answer plugin

# The stock image (entrypoint, /data, time zone) with only the binary replaced
FROM stock
LABEL org.opencontainers.image.title="Apache Answer with the webhook plugin" \
      org.opencontainers.image.description="Apache Answer plus a plugin that sends signed webhooks for new and edited questions" \
      org.opencontainers.image.source="https://github.com/astermd/answer-webhook-plugin" \
      org.opencontainers.image.url="https://www.astermd.com/" \
      org.opencontainers.image.vendor="AsterMD" \
      org.opencontainers.image.licenses="Apache-2.0"
COPY --from=build /usr/bin/new_answer /usr/bin/answer
