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

package load

import (
	"bytes"
	"errors"
	"io"
	"strings"
	"sync"
	"testing"
	"time"
)

// runFanOut fails the test if fanOut does not return, instead of hanging.
func runFanOut(t *testing.T, src io.Reader, n int, load func(i int, r io.Reader) error) error {
	t.Helper()
	done := make(chan error, 1)
	go func() { done <- fanOut(src, n, load) }()
	select {
	case err := <-done:
		return err
	case <-time.After(10 * time.Second):
		t.Fatal("fanOut did not return")
		return nil
	}
}

func Test_fanOut(t *testing.T) {
	// larger than a pipe write, so the loads read it in several chunks
	archive := strings.Repeat("image-archive", 100000)

	t.Run("every load reads the whole archive", func(t *testing.T) {
		var mu sync.Mutex
		got := map[int]string{}
		err := runFanOut(t, strings.NewReader(archive), 3, func(i int, r io.Reader) error {
			data, err := io.ReadAll(r)
			mu.Lock()
			got[i] = string(data)
			mu.Unlock()
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
		for i := 0; i < 3; i++ {
			if got[i] != archive {
				t.Errorf("load %d read %d bytes, want %d", i, len(got[i]), len(archive))
			}
		}
	})

	t.Run("a load that stops reading early does not block the others", func(t *testing.T) {
		var mu sync.Mutex
		got := map[int]int{}
		err := runFanOut(t, strings.NewReader(archive), 2, func(i int, r io.Reader) error {
			if i == 0 {
				_, err := r.Read(make([]byte, 10))
				return err
			}
			data, err := io.ReadAll(r)
			mu.Lock()
			got[i] = len(data)
			mu.Unlock()
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
		if got[1] != len(archive) {
			t.Errorf("load 1 read %d bytes, want %d", got[1], len(archive))
		}
	})

	t.Run("a failed load fails the command", func(t *testing.T) {
		loadErr := errors.New("invalid tar header")
		err := runFanOut(t, strings.NewReader(archive), 3, func(i int, r io.Reader) error {
			if i == 1 {
				return loadErr
			}
			_, err := io.Copy(io.Discard, r)
			return err
		})
		if !errors.Is(err, loadErr) {
			t.Fatalf("got error %v, want %v", err, loadErr)
		}
	})

	t.Run("a failed read of the archive fails the command", func(t *testing.T) {
		readErr := errors.New("read failed")
		src := io.MultiReader(bytes.NewReader([]byte(archive)), errReader{readErr})
		err := runFanOut(t, src, 2, func(_ int, r io.Reader) error {
			_, err := io.Copy(io.Discard, r)
			return err
		})
		if !errors.Is(err, readErr) {
			t.Fatalf("got error %v, want %v", err, readErr)
		}
	})
}

type errReader struct{ err error }

func (r errReader) Read([]byte) (int, error) { return 0, r.err }
