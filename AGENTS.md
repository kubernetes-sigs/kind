# AGENTS.md

Read the [contributing guide](site/content/docs/contributing/getting-started.md) before
starting work. Discuss a new feature in a
[feature request issue](https://github.com/kubernetes-sigs/kind/issues/new?labels=kind%2Ffeature&template=enhancement.md)
before writing code or opening a PR, and check it against the
[project scope](site/content/docs/contributing/project-scope.md) first.

See the [development guide](site/content/docs/contributing/development.md) for build, test,
lint, and docs workflows, and the [design principles](site/content/docs/design/principles.md)
for how kind approaches compatibility and scope.

## Go version

The `go` directive in `go.mod` sets the minimum Go language version kind supports. Write code
that compiles at that version: no language features or standard library packages newer than
it. `.go-version` is the compiler used to build release binaries, not the language level, so
the toolchain accepting newer code does not make it valid here.

## Building and testing

Use the `make` targets instead of running `go` directly. They install the toolchain from
`.go-version` via `hack/build/setup-go.sh`, so no system Go is needed.

- `make build` writes the binary to `bin/kind`. `bin/` and `_artifacts/` are gitignored.
- `make unit` runs hermetic tests (`-short -tags=nointegration`).
- `make integration` runs only `TestIntegration*` tests. These need a container runtime such
  as docker.
- `make verify` runs golangci-lint (`hack/tools/.golangci.yml`), the generated-code check,
  shellcheck (via docker), and the license header check. `make lint` runs only golangci-lint.

The repo has separate Go modules at the root, `hack/tools`, `images/kindnetd`, and `site`.
`go build ./...` at the root does not cover `images/kindnetd`; `make lint` does, with
`GOOS=linux`.

## Integration tests

An integration test needs all three of these, or `make unit` runs it or `make integration`
misses it:

- the `//go:build !nointegration` build tag
- a name starting with `TestIntegration`
- a call to `integration.MaybeSkip(t)` from `pkg/internal/integration` at the top of the test

## Generated code

After changing types in `pkg/apis/config/v1alpha4` or `pkg/internal/apis/config`, run
`make generate`. Do not edit `zz_generated.deepcopy.go` by hand.

`make generate` only covers deepcopy. Conversion
(`pkg/internal/apis/config/convert_v1alpha4.go`), defaulting, and validation are hand-written:
update them alongside the types, or a new field is silently dropped.

## Public API

Any package outside an `internal/` directory can be imported by other projects. Put new code
in the nearest `internal/` package (e.g. `pkg/cluster/internal/...`) unless it is meant to be
public, and follow "Avoid Breaking Users" and "Follow Kubernetes API Conventions" in the
design principles.

## License header

New Go, shell, and Dockerfile files start with the matching header from `hack/boilerplate/`.

## Contributing with AI assistance

Follow the Kubernetes [AI guidance](https://www.kubernetes.dev/docs/guide/contributing/#ai-guidance):

- Do not add `Co-authored-by`, `Assisted-by`, `Co-developed-by`, or any other trailer that
  credits an AI tool, and do not list an AI tool as a commit author.
- Do not write large commit messages; large AI-generated commit messages are not allowed.
- Do not write replies to review comments; the human author writes those.
- Keep changes small. Split a large change, or ask for guidance in a draft PR before
  continuing.
- A PR description for AI-assisted work must disclose it, for example: "This PR was written
  in part with the assistance of generative AI." If AI generated the changes, explain how
  in the PR description. It should not identify a specific tool or harness.
- Run `make unit` and `make verify` before handing the change back for review.

## Images

Most changes do not touch the base or node images. To test a base image change, build it
with `make -C images/base quick` and pass it to `kind build node-image --base-image`.
Maintainers bump `DefaultBaseImage` in `pkg/build/nodeimage/defaults.go` after pushing a
release image; leave it unchanged in PRs.
