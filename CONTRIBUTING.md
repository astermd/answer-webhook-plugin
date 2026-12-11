# Contributing

Thanks for helping! Bug reports, ideas and pull requests are all welcome.

## Before you start

- **Bugs and ideas:** open an [issue](https://github.com/astermd/answer-webhook-plugin/issues) first, so we can agree on the approach before you write code.
- **Security problems:** don't open an issue. Follow [SECURITY.md](SECURITY.md).

## Making a change

1. Fork the repository and create a branch from `main`.
2. Make your change, with tests. The `hook/` package doesn't import Answer, so most logic can be tested there quickly.
3. Run the same checks as CI (Go 1.25 or later):

   ```bash
   gofmt -l .
   go vet ./...
   go test -race ./...
   ```

   If you changed the `Dockerfile` or `patches/`, also build the image: `docker build -t answer-webhook:dev .`
4. Add a line under `## [Unreleased]` in [CHANGELOG.md](CHANGELOG.md) if users would notice the change.
5. Open a pull request. `main` is protected: every change goes through a pull request, and CI must pass before it can be merged.

## Changing the webhook format

Receivers depend on the headers and the JSON bodies. Adding a field is fine. Renaming or removing one, or changing the signature, breaks receivers: it needs a strong reason and a clear note in the changelog.

## Releasing (maintainers)

1. Update `Version` in `plugin.go`, the version in the README's examples and compatibility table, and move the `Unreleased` changelog entries under the new version.
2. Merge that through a pull request.
3. Tag the merge commit and push the tag:

   ```bash
   git tag -a v0.0.2 -m "v0.0.2"
   git push origin v0.0.2
   ```

The `Release` workflow checks that the tag matches `plugin.go` and the changelog, runs the tests, publishes `ghcr.io/astermd/answer-webhook:<Answer version>-<plugin version>` and `:<Answer version>` for every supported Answer release (and `latest`), and creates the GitHub release.

The floating tags always move to the last tag pushed, so release fixes from `main` rather than tagging an older branch. The very first publish creates the GHCR package as private: set it to public once in the package's settings.

## Supporting a new Answer release

1. Add the version to the `answer` lists in `.github/workflows/ci.yml` and `release.yml` (and the release notes loop), set `LATEST_ANSWER` in `release.yml` and `ANSWER_VERSION` in the `Dockerfile` if it's the newest, and update the README's compatibility table.
2. Push a branch. CI builds the image and checks the patch for every listed release. If the patch doesn't fit the new source, put an adjusted copy in `patches/<version>/` (see `patches/2.0.0/`); the `Dockerfile` uses that folder when it exists.
3. Check that the stock image's bundled plugins (`docker run --rm --entrypoint answer apache/answer:X.Y.Z plugin`) still match the `--with` lines in the `Dockerfile`.
4. Keep `go.mod` pinned to the *oldest* supported Answer release, so `answer build` never pulls a newer Answer into someone's build. Answer's Go module has no `/v2` path, so pin it by commit: `go get github.com/apache/answer@<commit of the vX.Y.Z tag> && go mod tidy`.
5. Test the image on a throwaway copy of a site before using it on a live one.
