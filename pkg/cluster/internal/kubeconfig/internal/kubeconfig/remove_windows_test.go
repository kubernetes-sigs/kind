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

package kubeconfig

import (
	"os"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"testing"
)

func TestRemoveKINDReleasesKubeconfig(t *testing.T) {
	const kubeconfig = `apiVersion: v1
kind: Config
clusters:
- name: kind-demo
  cluster:
    server: https://127.0.0.1:6443
contexts:
- name: kind-demo
  context:
    cluster: kind-demo
current-context: kind-demo
`
	path := filepath.Join(t.TempDir(), "config")
	if err := os.WriteFile(path, []byte(kubeconfig), 0600); err != nil {
		t.Fatalf("write kubeconfig: %v", err)
	}

	// Prevent the garbage collector from closing a leaked file before os.Remove.
	gcPercent := debug.SetGCPercent(-1)
	defer func() {
		debug.SetGCPercent(gcPercent)
		runtime.GC()
	}()

	if err := RemoveKIND("demo", path); err != nil {
		t.Fatalf("remove kind entries: %v", err)
	}
	if err := os.Remove(path); err != nil {
		t.Fatalf("delete kubeconfig after cleanup: %v", err)
	}
}
