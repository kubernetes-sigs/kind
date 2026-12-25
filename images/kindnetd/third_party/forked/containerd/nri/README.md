# Forked containerd/nri packages

This directory contains a minimal subset of [github.com/containerd/nri] at tag
`v0.12.5`, forked to allow `kindnetd` to speak the NRI protocol without pulling
in `github.com/tetratelabs/wazero`, `github.com/knqyf263/go-plugin`,
`github.com/containerd/ttrpc`, `google.golang.org/grpc`, or `sirupsen/logrus`.

## Files

- `LICENSE`: Unmodified Apache-2.0 license from `containerd/nri@v0.12.5`.
- `pkg/api/api.pb.go`: Unmodified generated protobuf types from
  `containerd/nri@v0.12.5` (WASM/`go-plugin` files in upstream `pkg/api` are
  intentionally omitted).
- `pkg/api/api_ttrpc.pb.go`: From `containerd/nri@v0.12.5` with the `ttrpc`
  import path rewritten to the forked `ttrpc` package.
- `pkg/api/event.go`: Unmodified `EventMask` helpers from
  `containerd/nri@v0.12.5`.
- `pkg/net/conn.go`: From `containerd/nri@v0.12.5`.
- `pkg/net/multiplex/ttrpc.go`: Unmodified connection ID and frame size
  constants from `containerd/nri@v0.12.5`.
- `pkg/net/multiplex/mux.go`: Forked from `containerd/nri@v0.12.5` with import
  paths rewritten to the forked `pkg/net` and `ttrpc` packages, stream-safe
  `pending` buffering in `conn.Read`, empty-frame skipping, drain-on-close, and
  minimal `golangci-lint` fixes.

[github.com/containerd/nri]: https://github.com/containerd/nri
