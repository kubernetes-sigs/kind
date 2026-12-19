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

package kind

import (
	"strings"
	"testing"

	"sigs.k8s.io/kind/pkg/cmd"
	"sigs.k8s.io/kind/pkg/log"
)

func TestClusterNameFlagCompletionRegistered(t *testing.T) {
	t.Parallel()

	root := NewCommand(log.NoopLogger{}, cmd.IOStreams{})

	commandsWithNameCompletion := [][]string{
		{"delete", "cluster"},
		{"export", "kubeconfig"},
		{"export", "logs"},
		{"get", "kubeconfig"},
		{"get", "nodes"},
		{"load", "docker-image"},
		{"load", "image-archive"},
	}

	for _, path := range commandsWithNameCompletion {
		subcmd, remaining, err := root.Find(path)
		if err != nil || len(remaining) != 0 {
			t.Fatalf("Find(%q) failed: err=%v, remaining=%q", strings.Join(path, " "), err, remaining)
		}
		fn, exists := subcmd.GetFlagCompletionFunc("name")
		if !exists || fn == nil {
			t.Errorf("command %q is missing --name flag completion", subcmd.CommandPath())
		}
	}

	createClusterCmd, remaining, err := root.Find([]string{"create", "cluster"})
	if err != nil || len(remaining) != 0 {
		t.Fatalf("Find(%q) failed: err=%v, remaining=%q", "create cluster", err, remaining)
	}
	if _, exists := createClusterCmd.GetFlagCompletionFunc("name"); exists {
		t.Errorf("command %q should not complete existing cluster names for --name", createClusterCmd.CommandPath())
	}
}
