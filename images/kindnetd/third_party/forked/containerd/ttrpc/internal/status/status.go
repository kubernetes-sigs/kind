/*
Copyright The Kubernetes Authors.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

// Package status implements the minimal gRPC status error wrapper used by the
// forked ttrpc package without pulling google.golang.org/grpc into kindnetd.
package status

import (
	"errors"
	"fmt"

	"sigs.k8s.io/kind/images/kindnetd/third_party/forked/containerd/ttrpc/internal/codes"
	spb "sigs.k8s.io/kind/images/kindnetd/third_party/forked/googleapis/rpc/status"
)

// Status represents an RPC status code, message, and details.
type Status struct {
	s *spb.Status
}

// New returns a Status representing c and msg.
func New(c codes.Code, msg string) *Status {
	return &Status{s: &spb.Status{Code: int32(c), Message: msg}}
}

// Newf returns New(c, fmt.Sprintf(format, a...)).
func Newf(c codes.Code, format string, a ...any) *Status {
	return New(c, fmt.Sprintf(format, a...))
}

// Errorf returns Error(c, fmt.Sprintf(format, a...)).
func Errorf(c codes.Code, format string, a ...any) error {
	return Newf(c, format, a...).Err()
}

// FromProto returns a Status representing s.
func FromProto(s *spb.Status) *Status {
	return &Status{s: s}
}

// ErrorProto returns an error representing s. If s is nil or OK, it returns nil.
func ErrorProto(s *spb.Status) error {
	return FromProto(s).Err()
}

// FromError returns a Status representing err if it was produced by this
// package or implements GRPCStatus() *Status. For nil err it returns OK, true.
func FromError(err error) (*Status, bool) {
	if err == nil {
		return New(codes.OK, ""), true
	}
	var se interface{ GRPCStatus() *Status }
	if errors.As(err, &se) {
		return se.GRPCStatus(), true
	}
	return New(codes.Unknown, err.Error()), false
}

// Code returns the status code contained in s.
func (s *Status) Code() codes.Code {
	if s == nil || s.s == nil {
		return codes.OK
	}
	return codes.Code(s.s.Code)
}

// Message returns the message contained in s.
func (s *Status) Message() string {
	if s == nil || s.s == nil {
		return ""
	}
	return s.s.Message
}

// Proto returns s's status as an spb.Status proto message.
func (s *Status) Proto() *spb.Status {
	if s == nil {
		return nil
	}
	return s.s
}

// Err returns an immutable error representing s; returns nil if s.Code() == OK.
func (s *Status) Err() error {
	if s.Code() == codes.OK {
		return nil
	}
	return &statusError{s: s.s}
}

type statusError struct {
	s *spb.Status
}

func (e *statusError) Error() string {
	st := FromProto(e.s)
	return fmt.Sprintf("rpc error: code = %s desc = %s", st.Code(), st.Message())
}

func (e *statusError) GRPCStatus() *Status {
	return FromProto(e.s)
}
