/*
Copyright 2019 The Kubernetes Authors.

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

package nodeutils

import (
	"bytes"
	"context"
	"errors"
	"io"
	"strings"
	"testing"

	"sigs.k8s.io/kind/pkg/exec"
)

func TestParseSnapshotter(t *testing.T) {
	// a real, known kind node containerd config
	config := `disabled_plugins = []
	imports = ["/etc/containerd/config.toml"]
	oom_score = 0
	plugin_dir = ""
	required_plugins = []
	root = "/var/lib/containerd"
	state = "/run/containerd"
	version = 2
	
	[cgroup]
	  path = ""
	
	[debug]
	  address = ""
	  format = ""
	  gid = 0
	  level = ""
	  uid = 0
	
	[grpc]
	  address = "/run/containerd/containerd.sock"
	  gid = 0
	  max_recv_message_size = 16777216
	  max_send_message_size = 16777216
	  tcp_address = ""
	  tcp_tls_cert = ""
	  tcp_tls_key = ""
	  uid = 0
	
	[metrics]
	  address = ""
	  grpc_histogram = false
	
	[plugins]
	
	  [plugins."io.containerd.gc.v1.scheduler"]
		deletion_threshold = 0
		mutation_threshold = 100
		pause_threshold = 0.02
		schedule_delay = "0s"
		startup_delay = "100ms"
	
	  [plugins."io.containerd.grpc.v1.cri"]
		disable_apparmor = false
		disable_cgroup = false
		disable_hugetlb_controller = true
		disable_proc_mount = false
		disable_tcp_service = true
		enable_selinux = false
		enable_tls_streaming = false
		ignore_image_defined_volumes = false
		max_concurrent_downloads = 3
		max_container_log_line_size = 16384
		netns_mounts_under_state_dir = false
		restrict_oom_score_adj = false
		sandbox_image = "registry.k8s.io/pause:3.7"
		selinux_category_range = 1024
		stats_collect_period = 10
		stream_idle_timeout = "4h0m0s"
		stream_server_address = "127.0.0.1"
		stream_server_port = "0"
		systemd_cgroup = false
		tolerate_missing_hugetlb_controller = true
		unset_seccomp_profile = ""
	
		[plugins."io.containerd.grpc.v1.cri".cni]
		  bin_dir = "/opt/cni/bin"
		  conf_dir = "/etc/cni/net.d"
		  conf_template = ""
		  max_conf_num = 1
	
		[plugins."io.containerd.grpc.v1.cri".containerd]
		  default_runtime_name = "runc"
		  disable_snapshot_annotations = true
		  discard_unpacked_layers = true
		  no_pivot = false
		  snapshotter = "overlayfs"
	
		  [plugins."io.containerd.grpc.v1.cri".containerd.default_runtime]
			base_runtime_spec = ""
			container_annotations = []
			pod_annotations = []
			privileged_without_host_devices = false
			runtime_engine = ""
			runtime_root = ""
			runtime_type = ""
	
			[plugins."io.containerd.grpc.v1.cri".containerd.default_runtime.options]
	
		  [plugins."io.containerd.grpc.v1.cri".containerd.runtimes]
	
			[plugins."io.containerd.grpc.v1.cri".containerd.runtimes.runc]
			  base_runtime_spec = "/etc/containerd/cri-base.json"
			  container_annotations = []
			  pod_annotations = []
			  privileged_without_host_devices = false
			  runtime_engine = ""
			  runtime_root = ""
			  runtime_type = "io.containerd.runc.v2"
	
			  [plugins."io.containerd.grpc.v1.cri".containerd.runtimes.runc.options]
	
			[plugins."io.containerd.grpc.v1.cri".containerd.runtimes.test-handler]
			  base_runtime_spec = ""
			  container_annotations = []
			  pod_annotations = []
			  privileged_without_host_devices = false
			  runtime_engine = ""
			  runtime_root = ""
			  runtime_type = "io.containerd.runc.v2"
	
			  [plugins."io.containerd.grpc.v1.cri".containerd.runtimes.test-handler.options]
	
		  [plugins."io.containerd.grpc.v1.cri".containerd.untrusted_workload_runtime]
			base_runtime_spec = ""
			container_annotations = []
			pod_annotations = []
			privileged_without_host_devices = false
			runtime_engine = ""
			runtime_root = ""
			runtime_type = ""
	
			[plugins."io.containerd.grpc.v1.cri".containerd.untrusted_workload_runtime.options]
	
		[plugins."io.containerd.grpc.v1.cri".image_decryption]
		  key_model = "node"
	
		[plugins."io.containerd.grpc.v1.cri".registry]
		  config_path = ""
	
		  [plugins."io.containerd.grpc.v1.cri".registry.auths]
	
		  [plugins."io.containerd.grpc.v1.cri".registry.configs]
	
		  [plugins."io.containerd.grpc.v1.cri".registry.headers]
	
		  [plugins."io.containerd.grpc.v1.cri".registry.mirrors]
	
		[plugins."io.containerd.grpc.v1.cri".x509_key_pair_streaming]
		  tls_cert_file = ""
		  tls_key_file = ""
	
	  [plugins."io.containerd.internal.v1.opt"]
		path = "/opt/containerd"
	
	  [plugins."io.containerd.internal.v1.restart"]
		interval = "10s"
	
	  [plugins."io.containerd.metadata.v1.bolt"]
		content_sharing_policy = "shared"
	
	  [plugins."io.containerd.monitor.v1.cgroups"]
		no_prometheus = false
	
	  [plugins."io.containerd.runtime.v1.linux"]
		no_shim = false
		runtime = "runc"
		runtime_root = ""
		shim = "containerd-shim"
		shim_debug = false
	
	  [plugins."io.containerd.runtime.v2.task"]
		platforms = ["linux/amd64"]
	
	  [plugins."io.containerd.service.v1.diff-service"]
		default = ["walking"]
	
	  [plugins."io.containerd.snapshotter.v1.aufs"]
		root_path = ""
	
	  [plugins."io.containerd.snapshotter.v1.btrfs"]
		root_path = ""
	
	  [plugins."io.containerd.snapshotter.v1.devmapper"]
		async_remove = false
		base_image_size = ""
		pool_name = ""
		root_path = ""
	
	  [plugins."io.containerd.snapshotter.v1.native"]
		root_path = ""
	
	  [plugins."io.containerd.snapshotter.v1.overlayfs"]
		root_path = ""
	
	  [plugins."io.containerd.snapshotter.v1.zfs"]
		root_path = ""
	
	[proxy_plugins]
	
	  [proxy_plugins.fuse-overlayfs]
		address = "/run/containerd-fuse-overlayfs.sock"
		type = "snapshot"
	
	[stream_processors]
	
	  [stream_processors."io.containerd.ocicrypt.decoder.v1.tar"]
		accepts = ["application/vnd.oci.image.layer.v1.tar+encrypted"]
		args = ["--decryption-keys-path", "/etc/containerd/ocicrypt/keys"]
		env = ["OCICRYPT_KEYPROVIDER_CONFIG=/etc/containerd/ocicrypt/ocicrypt_keyprovider.conf"]
		path = "ctd-decoder"
		returns = "application/vnd.oci.image.layer.v1.tar"
	
	  [stream_processors."io.containerd.ocicrypt.decoder.v1.tar.gzip"]
		accepts = ["application/vnd.oci.image.layer.v1.tar+gzip+encrypted"]
		args = ["--decryption-keys-path", "/etc/containerd/ocicrypt/keys"]
		env = ["OCICRYPT_KEYPROVIDER_CONFIG=/etc/containerd/ocicrypt/ocicrypt_keyprovider.conf"]
		path = "ctd-decoder"
		returns = "application/vnd.oci.image.layer.v1.tar+gzip"
	
	[timeouts]
	  "io.containerd.timeout.shim.cleanup" = "5s"
	  "io.containerd.timeout.shim.load" = "5s"
	  "io.containerd.timeout.shim.shutdown" = "3s"
	  "io.containerd.timeout.task.state" = "2s"
	
	[ttrpc]
	  address = ""
	  gid = 0
	  uid = 0`
	snapshotter, err := parseSnapshotter(config)
	if err != nil {
		t.Fatalf("unexpected error parsing config: %v", err)
	}
	if snapshotter != "overlayfs" {
		t.Fatalf(`unexpected parsed snapshotter: %q, expected "overlayfs"`, snapshotter)
	}

	// sanity check parsing an empty config
	_, err = parseSnapshotter("")
	if err == nil {
		t.Fatal("expected error parsing empty config")
	}

	// sanity check parsing invalid toml
	_, err = parseSnapshotter("aaaa")
	if err == nil {
		t.Fatal("expected error parsing invalid config")
	}

	// test version 3 config
	configV3 := `version = 3
[plugins]
  [plugins."io.containerd.cri.v1.images"]
    snapshotter = "overlayfs"`
	snapshotter, err = parseSnapshotter(configV3)
	if err != nil {
		t.Fatalf("unexpected error parsing config v3: %v", err)
	}
	if snapshotter != "overlayfs" {
		t.Fatalf(`unexpected parsed snapshotter for v3: %q, expected "overlayfs"`, snapshotter)
	}

	// test version 4 config
	configV4 := `version = 4
[plugins]
  [plugins."io.containerd.cri.v1.images"]
    snapshotter = "btrfs"`
	snapshotter, err = parseSnapshotter(configV4)
	if err != nil {
		t.Fatalf("unexpected error parsing config v4: %v", err)
	}
	if snapshotter != "btrfs" {
		t.Fatalf(`unexpected parsed snapshotter for v4: %q, expected "btrfs"`, snapshotter)
	}
}

// fakeNode is a node which records the ctr images import commands run
// against it, and fails them when the flags are not supported
type fakeNode struct {
	// supportsSkipMissing is whether ctr has the --skip-missing flag
	supportsSkipMissing bool
	// imports are the args and the stdin of each ctr images import
	imports [][]string
	stdins  []string
}

func (n *fakeNode) String() string              { return "fake" }
func (n *fakeNode) Role() (string, error)       { return "", nil }
func (n *fakeNode) IP() (string, string, error) { return "", "", nil }
func (n *fakeNode) SerialLogs(io.Writer) error  { return nil }
func (n *fakeNode) Command(c string, a ...string) exec.Cmd {
	return &fakeCmd{node: n, args: append([]string{c}, a...)}
}
func (n *fakeNode) CommandContext(_ context.Context, c string, a ...string) exec.Cmd {
	return n.Command(c, a...)
}

type fakeCmd struct {
	node   *fakeNode
	args   []string
	stdin  io.Reader
	stdout io.Writer
}

func (c *fakeCmd) SetEnv(...string) exec.Cmd      { return c }
func (c *fakeCmd) SetStdin(r io.Reader) exec.Cmd  { c.stdin = r; return c }
func (c *fakeCmd) SetStdout(w io.Writer) exec.Cmd { c.stdout = w; return c }
func (c *fakeCmd) SetStderr(io.Writer) exec.Cmd   { return c }
func (c *fakeCmd) Run() error {
	joined := strings.Join(c.args, " ")
	switch {
	case joined == "containerd config dump":
		_, _ = io.WriteString(c.stdout, "version = 2\n[plugins.\"io.containerd.grpc.v1.cri\".containerd]\nsnapshotter = \"overlayfs\"\n")
		return nil
	case strings.HasPrefix(joined, "ctr --namespace=k8s.io images import "):
		// ctr reads some or all of the archive before failing
		b, _ := io.ReadAll(c.stdin)
		c.node.imports = append(c.node.imports, c.args)
		c.node.stdins = append(c.node.stdins, string(b))
		if !c.node.supportsSkipMissing && strings.Contains(joined, " --skip-missing ") {
			return &exec.RunError{
				Command: c.args,
				// as output by ctr in containerd 1.7 and 2.x
				Output: []byte("Incorrect Usage: flag provided but not defined: -skip-missing\n\nNAME:\n   ctr images import\n\nctr: flag provided but not defined: -skip-missing\n"),
				Inner:  errExit,
			}
		}
		return nil
	}
	return &exec.RunError{Command: c.args, Output: []byte("unexpected command"), Inner: errExit}
}

// errExit is the underlying error of the failed fake commands
var errExit = errors.New("exit status 1")

// unseekable hides the Seek method of the reader
type unseekable struct{ io.Reader }

func TestLoadImageArchiveSkipMissing(t *testing.T) {
	t.Parallel()
	const archive = "image archive"
	hasFlag := func(args []string) bool {
		return strings.Contains(strings.Join(args, " "), " --skip-missing ")
	}
	cases := []struct {
		name     string
		supports bool
		seekable bool
		// wantFlags is whether each expected import has the flag
		wantFlags []bool
	}{
		{name: "supported", supports: true, seekable: true, wantFlags: []bool{true}},
		{name: "unsupported retries without the flag", supports: false, seekable: true, wantFlags: []bool{true, false}},
		{name: "supported, cannot rewind", supports: true, seekable: false, wantFlags: []bool{false}},
		{name: "unsupported, cannot rewind", supports: false, seekable: false, wantFlags: []bool{false}},
	}
	for _, tc := range cases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			n := &fakeNode{supportsSkipMissing: tc.supports}
			var image io.Reader = bytes.NewReader([]byte(archive))
			if !tc.seekable {
				image = unseekable{image}
			}
			if err := LoadImageArchive(n, image); err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if len(n.imports) != len(tc.wantFlags) {
				t.Fatalf("expected %d imports, got %d: %v", len(tc.wantFlags), len(n.imports), n.imports)
			}
			for i, want := range tc.wantFlags {
				if got := hasFlag(n.imports[i]); got != want {
					t.Errorf("import %d: --skip-missing = %v, want %v", i, got, want)
				}
				// every attempt must be given the whole archive
				if n.stdins[i] != archive {
					t.Errorf("import %d: read %q, want %q", i, n.stdins[i], archive)
				}
			}
		})
	}
}

func TestLoadImageArchiveError(t *testing.T) {
	t.Parallel()
	// an import error which is not about the flag is returned, not retried
	n := &failingNode{fakeNode: fakeNode{supportsSkipMissing: true}}
	err := LoadImageArchive(n, bytes.NewReader([]byte("image archive")))
	if err == nil {
		t.Fatal("expected error")
	}
	if n.imports != 1 {
		t.Fatalf("expected 1 import, got %d", n.imports)
	}
}

type failingNode struct {
	fakeNode
	imports int
}

func (n *failingNode) Command(c string, a ...string) exec.Cmd {
	if c == "ctr" && len(a) > 0 && a[0] == "--namespace=k8s.io" {
		n.imports++
		return &errCmd{err: &exec.RunError{Command: append([]string{c}, a...), Output: []byte("ctr: content digest sha256:abc: not found"), Inner: errExit}}
	}
	return n.fakeNode.Command(c, a...)
}

type errCmd struct{ err error }

func (c *errCmd) Run() error                   { return c.err }
func (c *errCmd) SetEnv(...string) exec.Cmd    { return c }
func (c *errCmd) SetStdin(io.Reader) exec.Cmd  { return c }
func (c *errCmd) SetStdout(io.Writer) exec.Cmd { return c }
func (c *errCmd) SetStderr(io.Writer) exec.Cmd { return c }
