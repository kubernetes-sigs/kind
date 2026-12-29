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
	"bytes"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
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

// TestMain lets this test binary stand in for the container runtime. The actual
// Cobra command and provider still run normally; only docker's responses are
// controlled so the tests don't need a running engine or cluster.
func TestMain(m *testing.M) {
	if os.Getenv("KIND_TEST_FAKE_DOCKER") == "1" {
		os.Exit(fakeDocker(os.Args[1:]))
	}
	os.Exit(m.Run())
}

func fakeDocker(args []string) int {
	switch {
	case len(args) == 6 && args[0] == "ps" && args[1] == "-a" &&
		args[2] == "--filter" && args[4] == "--format" && args[5] == "{{.Names}}":
		const prefix = "label=io.x-k8s.kind.cluster="
		if !strings.HasPrefix(args[3], prefix) {
			return 1
		}
		name := strings.TrimPrefix(args[3], prefix)
		switch name {
		case "kind", "env", "custom":
			fmt.Printf("%s-control-plane\n%s-worker\n%s-external-load-balancer\n", name, name, name)
		case "empty":
		default:
			return 1
		}
	case len(args) == 4 && args[0] == "inspect" && args[1] == "--format":
		switch {
		case strings.HasSuffix(args[3], "-control-plane"):
			fmt.Println("control-plane")
		case strings.HasSuffix(args[3], "-worker"):
			fmt.Println("worker")
		case strings.HasSuffix(args[3], "-external-load-balancer"):
			fmt.Println("external-load-balancer")
		default:
			return 1
		}
	default:
		return 1
	}
	return 0
}

func TestLoadNodeFlagCompletion(t *testing.T) {
	dir := t.TempDir()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	binary, err := os.ReadFile(exe)
	if err != nil {
		t.Fatal(err)
	}
	fake := filepath.Join(dir, "docker")
	if runtime.GOOS == "windows" {
		fake += ".exe"
	}
	if err := os.WriteFile(fake, binary, 0755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("KIND_EXPERIMENTAL_PROVIDER", "docker")
	t.Setenv("KIND_TEST_FAKE_DOCKER", "1")

	for _, subcommand := range []string{"docker-image", "image-archive"} {
		t.Run(subcommand, func(t *testing.T) {
			for _, tc := range []struct {
				name string
				env  string
				args []string
				want string
			}{
				{name: "default", args: []string{"--nodes", ""}, want: "kind-control-plane\nkind-worker\n:4\n"},
				{name: "environment", env: "env", args: []string{"--nodes", ""}, want: "env-control-plane\nenv-worker\n:4\n"},
				{name: "explicit", env: "env", args: []string{"--name", "custom", "--nodes", ""}, want: "custom-control-plane\ncustom-worker\n:4\n"},
				{name: "short flag", env: "env", args: []string{"-n", "custom", "--nodes="}, want: "custom-control-plane\ncustom-worker\n:4\n"},
				{name: "comma separated", args: []string{"--nodes", "kind-control-plane,"}, want: "kind-control-plane,kind-control-plane\nkind-control-plane,kind-worker\n:4\n"},
				{name: "empty", args: []string{"--name", "empty", "--nodes", ""}, want: ":4\n"},
				{name: "error", args: []string{"--name", "broken", "--nodes", ""}, want: ":1\n"},
			} {
				t.Run(tc.name, func(t *testing.T) {
					t.Setenv("KIND_CLUSTER_NAME", tc.env)
					var out bytes.Buffer
					root := NewCommand(log.NoopLogger{}, cmd.IOStreams{Out: &out, ErrOut: io.Discard})
					root.SetArgs(append([]string{"__complete", "load", subcommand, "image"}, tc.args...))
					if err := root.Execute(); err != nil {
						t.Fatal(err)
					}
					if got := out.String(); got != tc.want {
						t.Errorf("completion = %q, want %q", got, tc.want)
					}
				})
			}
		})
	}
}
