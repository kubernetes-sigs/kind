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

package nerdctl

import (
	"testing"

	"sigs.k8s.io/kind/pkg/internal/apis/config"
	"sigs.k8s.io/kind/pkg/internal/assert"
)

func Test_generateMountBindings(t *testing.T) {
	t.Parallel()
	cases := []struct {
		Name          string
		Mounts        []config.Mount
		ExpectedArgs  []string
		ExpectedError bool
	}{
		// paths without ':' must keep the exact --volume output from before
		{
			Name:         "no mounts",
			Mounts:       nil,
			ExpectedArgs: []string{},
		},
		{
			Name: "volume: plain",
			Mounts: []config.Mount{
				{HostPath: "/tmp/a", ContainerPath: "/b"},
			},
			ExpectedArgs: []string{"--volume=/tmp/a:/b"},
		},
		{
			Name: "volume: readonly",
			Mounts: []config.Mount{
				{HostPath: "/tmp/a", ContainerPath: "/b", Readonly: true},
			},
			ExpectedArgs: []string{"--volume=/tmp/a:/b:ro"},
		},
		{
			Name: "volume: selinux relabel",
			Mounts: []config.Mount{
				{HostPath: "/tmp/a", ContainerPath: "/b", SelinuxRelabel: true},
			},
			ExpectedArgs: []string{"--volume=/tmp/a:/b:Z"},
		},
		{
			Name: "volume: propagation none",
			Mounts: []config.Mount{
				{HostPath: "/tmp/a", ContainerPath: "/b", Propagation: config.MountPropagationNone},
			},
			ExpectedArgs: []string{"--volume=/tmp/a:/b"},
		},
		{
			Name: "volume: propagation bidirectional",
			Mounts: []config.Mount{
				{HostPath: "/tmp/a", ContainerPath: "/b", Propagation: config.MountPropagationBidirectional},
			},
			ExpectedArgs: []string{"--volume=/tmp/a:/b:rshared"},
		},
		{
			Name: "volume: propagation host to container",
			Mounts: []config.Mount{
				{HostPath: "/tmp/a", ContainerPath: "/b", Propagation: config.MountPropagationHostToContainer},
			},
			ExpectedArgs: []string{"--volume=/tmp/a:/b:rslave"},
		},
		{
			Name: "volume: readonly, selinux relabel and bidirectional",
			Mounts: []config.Mount{
				{HostPath: "/tmp/a", ContainerPath: "/b", Readonly: true, SelinuxRelabel: true, Propagation: config.MountPropagationBidirectional},
			},
			ExpectedArgs: []string{"--volume=/tmp/a:/b:ro,Z,rshared"},
		},
		{
			Name: "volume: readonly and host to container",
			Mounts: []config.Mount{
				{HostPath: "/tmp/a", ContainerPath: "/b", Readonly: true, Propagation: config.MountPropagationHostToContainer},
			},
			ExpectedArgs: []string{"--volume=/tmp/a:/b:ro,rslave"},
		},
		{
			Name: "volume: comma in paths without colon is not an error",
			Mounts: []config.Mount{
				{HostPath: "/tmp/a,b", ContainerPath: "/c,d"},
			},
			ExpectedArgs: []string{"--volume=/tmp/a,b:/c,d"},
		},
		// paths with ':' must use --mount
		{
			Name: "mount: colon in container path",
			Mounts: []config.Mount{
				{HostPath: "/tmp/kind-certs", ContainerPath: "/etc/containerd/certs.d/localhost:5001"},
			},
			ExpectedArgs: []string{"--mount=type=bind,source=/tmp/kind-certs,target=/etc/containerd/certs.d/localhost:5001"},
		},
		{
			Name: "mount: colon in host path",
			Mounts: []config.Mount{
				{HostPath: "/tmp/kind-certs:5001", ContainerPath: "/etc/containerd/certs.d/localhost"},
			},
			ExpectedArgs: []string{"--mount=type=bind,source=/tmp/kind-certs:5001,target=/etc/containerd/certs.d/localhost"},
		},
		{
			Name: "mount: colon in both paths",
			Mounts: []config.Mount{
				{HostPath: "/tmp/kind-certs:5001", ContainerPath: "/etc/containerd/certs.d/localhost:5001"},
			},
			ExpectedArgs: []string{"--mount=type=bind,source=/tmp/kind-certs:5001,target=/etc/containerd/certs.d/localhost:5001"},
		},
		{
			Name: "mount: readonly",
			Mounts: []config.Mount{
				{HostPath: "/tmp/a", ContainerPath: "/b:1", Readonly: true},
			},
			ExpectedArgs: []string{"--mount=type=bind,source=/tmp/a,target=/b:1,readonly"},
		},
		{
			Name: "mount: propagation none",
			Mounts: []config.Mount{
				{HostPath: "/tmp/a", ContainerPath: "/b:1", Propagation: config.MountPropagationNone},
			},
			ExpectedArgs: []string{"--mount=type=bind,source=/tmp/a,target=/b:1"},
		},
		{
			Name: "mount: propagation bidirectional",
			Mounts: []config.Mount{
				{HostPath: "/tmp/a", ContainerPath: "/b:1", Propagation: config.MountPropagationBidirectional},
			},
			ExpectedArgs: []string{"--mount=type=bind,source=/tmp/a,target=/b:1,bind-propagation=rshared"},
		},
		{
			Name: "mount: propagation host to container",
			Mounts: []config.Mount{
				{HostPath: "/tmp/a", ContainerPath: "/b:1", Propagation: config.MountPropagationHostToContainer},
			},
			ExpectedArgs: []string{"--mount=type=bind,source=/tmp/a,target=/b:1,bind-propagation=rslave"},
		},
		{
			Name: "mount: readonly before bind-propagation",
			Mounts: []config.Mount{
				{HostPath: "/tmp/a:1", ContainerPath: "/b", Readonly: true, Propagation: config.MountPropagationBidirectional},
			},
			ExpectedArgs: []string{"--mount=type=bind,source=/tmp/a:1,target=/b,readonly,bind-propagation=rshared"},
		},
		// errors
		{
			Name: "error: colon with selinux relabel",
			Mounts: []config.Mount{
				{HostPath: "/tmp/a", ContainerPath: "/b:1", SelinuxRelabel: true},
			},
			ExpectedError: true,
		},
		{
			Name: "error: colon in host path and comma in container path",
			Mounts: []config.Mount{
				{HostPath: "/tmp/a:1", ContainerPath: "/b,c"},
			},
			ExpectedError: true,
		},
		{
			Name: "error: colon and comma in container path",
			Mounts: []config.Mount{
				{HostPath: "/tmp/a", ContainerPath: "/b:1,c"},
			},
			ExpectedError: true,
		},
		{
			Name: "error: comma in host path and colon in container path",
			Mounts: []config.Mount{
				{HostPath: "/tmp/a,b", ContainerPath: "/c:1"},
			},
			ExpectedError: true,
		},
		{
			Name: "error: one bad mount in a list fails the call",
			Mounts: []config.Mount{
				{HostPath: "/tmp/a", ContainerPath: "/b"},
				{HostPath: "/tmp/c", ContainerPath: "/d:1", SelinuxRelabel: true},
			},
			ExpectedError: true,
		},
		// mixed
		{
			Name: "mixed volume and mount keep order",
			Mounts: []config.Mount{
				{HostPath: "/tmp/a", ContainerPath: "/b", Readonly: true},
				{HostPath: "/tmp/kind-certs", ContainerPath: "/etc/containerd/certs.d/localhost:5001", Readonly: true},
				{HostPath: "/tmp/c", ContainerPath: "/d", Propagation: config.MountPropagationHostToContainer},
				{HostPath: "/tmp/e:1", ContainerPath: "/f", Propagation: config.MountPropagationBidirectional},
			},
			ExpectedArgs: []string{
				"--volume=/tmp/a:/b:ro",
				"--mount=type=bind,source=/tmp/kind-certs,target=/etc/containerd/certs.d/localhost:5001,readonly",
				"--volume=/tmp/c:/d:rslave",
				"--mount=type=bind,source=/tmp/e:1,target=/f,bind-propagation=rshared",
			},
		},
	}
	for _, tc := range cases {
		tc := tc // capture variable
		t.Run(tc.Name, func(t *testing.T) {
			t.Parallel()
			args, err := generateMountBindings(tc.Mounts...)
			assert.ExpectError(t, tc.ExpectedError, err)
			if tc.ExpectedError {
				return
			}
			// nil and empty are equivalent for the caller (append ... to args)
			if len(tc.ExpectedArgs) == 0 && len(args) == 0 {
				return
			}
			assert.DeepEqual(t, tc.ExpectedArgs, args)
		})
	}
}
