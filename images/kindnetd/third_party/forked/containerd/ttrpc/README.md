# Forked containerd/ttrpc

This directory contains a fork of [github.com/containerd/ttrpc] at tag
`v1.2.7`, forked so `kindnetd` can speak NRI over ttrpc without pulling in
`google.golang.org/grpc`, `google.golang.org/genproto/googleapis/rpc`,
`github.com/containerd/log`, or `github.com/sirupsen/logrus`.

## Changes from upstream `v1.2.7`

- Replaced `github.com/containerd/log` logging calls in `client.go` and
  `server.go` with `k8s.io/klog/v2`.
- Replaced `google.golang.org/genproto/googleapis/rpc/status` in `request.pb.go`
  with `sigs.k8s.io/kind/images/kindnetd/third_party/forked/googleapis/rpc/status`.
- Replaced `google.golang.org/grpc/codes` and `google.golang.org/grpc/status`
  with minimal local shims in `internal/codes` and `internal/status`.
- Applied minimal lint fixes where required by `kind`'s `golangci-lint` config.

[github.com/containerd/ttrpc]: https://github.com/containerd/ttrpc
