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

package multiplex

import (
	"bytes"
	"encoding/binary"
	"errors"
	"io"
	"net"
	"sync"
	"testing"
)

func TestMuxRoundTripMultipleStreams(t *testing.T) {
	c1, c2 := net.Pipe()
	m1 := Multiplex(c1, WithBlockedRead())
	m2 := Multiplex(c2, WithBlockedRead())
	defer func() { _ = m1.Close() }()
	defer func() { _ = m2.Close() }()

	s1Plugin, err := m1.Open(PluginServiceConn)
	if err != nil {
		t.Fatalf("Open PluginServiceConn: %v", err)
	}
	s1Runtime, err := m1.Open(RuntimeServiceConn)
	if err != nil {
		t.Fatalf("Open RuntimeServiceConn: %v", err)
	}
	s2Plugin, err := m2.Open(PluginServiceConn)
	if err != nil {
		t.Fatalf("Open PluginServiceConn: %v", err)
	}
	s2Runtime, err := m2.Open(RuntimeServiceConn)
	if err != nil {
		t.Fatalf("Open RuntimeServiceConn: %v", err)
	}
	m1.Unblock()
	m2.Unblock()

	pluginMsg := []byte("hello-plugin-stream")
	runtimeMsg := []byte("hello-runtime-stream-payload")

	var wg sync.WaitGroup
	errCh := make(chan error, 4)

	wg.Add(2)
	go func() {
		defer wg.Done()
		if _, err := s1Plugin.Write(pluginMsg); err != nil {
			errCh <- err
		}
	}()
	go func() {
		defer wg.Done()
		if _, err := s1Runtime.Write(runtimeMsg); err != nil {
			errCh <- err
		}
	}()

	gotPlugin := make([]byte, len(pluginMsg))
	gotRuntime := make([]byte, len(runtimeMsg))

	wg.Add(2)
	go func() {
		defer wg.Done()
		if _, err := io.ReadFull(s2Plugin, gotPlugin); err != nil {
			errCh <- err
		}
	}()
	go func() {
		defer wg.Done()
		if _, err := io.ReadFull(s2Runtime, gotRuntime); err != nil {
			errCh <- err
		}
	}()

	wg.Wait()
	close(errCh)
	for err := range errCh {
		t.Fatalf("unexpected stream error: %v", err)
	}

	if !bytes.Equal(gotPlugin, pluginMsg) {
		t.Fatalf("plugin stream mismatch: got %q, want %q", gotPlugin, pluginMsg)
	}
	if !bytes.Equal(gotRuntime, runtimeMsg) {
		t.Fatalf("runtime stream mismatch: got %q, want %q", gotRuntime, runtimeMsg)
	}
}

func TestMuxSplitReads(t *testing.T) {
	c1, c2 := net.Pipe()
	m1 := Multiplex(c1, WithBlockedRead())
	m2 := Multiplex(c2, WithBlockedRead())
	defer func() { _ = m1.Close() }()
	defer func() { _ = m2.Close() }()

	s1, err := m1.Open(PluginServiceConn)
	if err != nil {
		t.Fatal(err)
	}
	s2, err := m2.Open(PluginServiceConn)
	if err != nil {
		t.Fatal(err)
	}
	m1.Unblock()
	m2.Unblock()

	want := bytes.Repeat([]byte("abcdefghij"), 100)
	go func() {
		_, _ = s1.Write(want)
	}()

	var got []byte
	buf := make([]byte, 7)
	for len(got) < len(want) {
		n, err := s2.Read(buf)
		if err != nil {
			t.Fatalf("unexpected read error: %v", err)
		}
		if n == 0 {
			t.Fatal("Read returned 0 bytes without error")
		}
		got = append(got, buf[:n]...)
	}
	if !bytes.Equal(got, want) {
		t.Fatalf("split read mismatch: got %d bytes, want %d bytes", len(got), len(want))
	}
}

func TestMuxLargeChunking(t *testing.T) {
	c1, c2 := net.Pipe()
	m1 := Multiplex(c1, WithBlockedRead())
	m2 := Multiplex(c2, WithBlockedRead())
	defer func() { _ = m1.Close() }()
	defer func() { _ = m2.Close() }()

	s1, err := m1.Open(PluginServiceConn)
	if err != nil {
		t.Fatal(err)
	}
	s2, err := m2.Open(PluginServiceConn)
	if err != nil {
		t.Fatal(err)
	}
	m1.Unblock()
	m2.Unblock()

	want := make([]byte, maxPayloadSize+128)
	for i := range want {
		want[i] = byte(i % 251)
	}

	writeErr := make(chan error, 1)
	go func() {
		n, err := s1.Write(want)
		if err == nil && n != len(want) {
			err = io.ErrShortWrite
		}
		writeErr <- err
	}()

	got := make([]byte, len(want))
	if _, err := io.ReadFull(s2, got); err != nil {
		t.Fatalf("ReadFull failed: %v", err)
	}
	if err := <-writeErr; err != nil {
		t.Fatalf("Write failed: %v", err)
	}
	if !bytes.Equal(got, want) {
		t.Fatal("large chunked payload mismatch")
	}
}

func TestMuxRejectsOversizedFrame(t *testing.T) {
	c1, c2 := net.Pipe()
	m := Multiplex(c2, WithBlockedRead())
	defer func() { _ = m.Close() }()
	defer func() { _ = c1.Close() }()

	s, err := m.Open(PluginServiceConn)
	if err != nil {
		t.Fatal(err)
	}
	m.Unblock()

	go func() {
		var hdr [headerLen]byte
		binary.BigEndian.PutUint32(hdr[0:4], uint32(PluginServiceConn))
		binary.BigEndian.PutUint32(hdr[4:8], maxPayloadSize+1)
		_, _ = c1.Write(hdr[:])
	}()

	buf := make([]byte, 16)
	_, err = s.Read(buf)
	if err == nil {
		t.Fatal("expected error for oversized mux frame, got nil")
	}
	if errors.Is(err, io.EOF) {
		t.Fatal("expected oversized frame error, got io.EOF")
	}
}

func TestMuxSkipsEmptyAndUnknownFrames(t *testing.T) {
	c1, c2 := net.Pipe()
	m := Multiplex(c2, WithBlockedRead())
	defer func() { _ = m.Close() }()
	defer func() { _ = c1.Close() }()

	s, err := m.Open(PluginServiceConn)
	if err != nil {
		t.Fatal(err)
	}
	m.Unblock()

	want := []byte("valid-payload")
	go func() {
		writeRawFrame := func(id uint32, payload []byte) {
			var hdr [headerLen]byte
			binary.BigEndian.PutUint32(hdr[0:4], id)
			binary.BigEndian.PutUint32(hdr[4:8], uint32(len(payload)))
			_, _ = c1.Write(hdr[:])
			if len(payload) > 0 {
				_, _ = c1.Write(payload)
			}
		}
		writeRawFrame(uint32(PluginServiceConn), nil)
		writeRawFrame(99, []byte("ignored-conn-id"))
		writeRawFrame(uint32(PluginServiceConn), want)
	}()

	got := make([]byte, len(want))
	if _, err := io.ReadFull(s, got); err != nil {
		t.Fatalf("ReadFull failed: %v", err)
	}
	if !bytes.Equal(got, want) {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestMuxCloseDrainsBufferedAndUnblocks(t *testing.T) {
	c1, c2 := net.Pipe()
	m := Multiplex(c2, WithBlockedRead())
	defer func() { _ = m.Close() }()

	s, err := m.Open(PluginServiceConn)
	if err != nil {
		t.Fatal(err)
	}
	m.Unblock()

	want := []byte("buffered-before-eof")
	go func() {
		var hdr [headerLen]byte
		binary.BigEndian.PutUint32(hdr[0:4], uint32(PluginServiceConn))
		binary.BigEndian.PutUint32(hdr[4:8], uint32(len(want)))
		_, _ = c1.Write(hdr[:])
		_, _ = c1.Write(want)
		_ = c1.Close()
	}()

	got := make([]byte, len(want))
	if _, err := io.ReadFull(s, got); err != nil {
		t.Fatalf("failed to drain buffered frame: %v", err)
	}
	if !bytes.Equal(got, want) {
		t.Fatalf("got %q, want %q", got, want)
	}

	var extra [1]byte
	if _, err := s.Read(extra[:]); !errors.Is(err, io.EOF) {
		t.Fatalf("expected io.EOF after drain, got %v", err)
	}
}
