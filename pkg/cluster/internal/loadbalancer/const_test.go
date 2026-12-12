/*
Copyright 2026 The Kubernetes Authors.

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

package loadbalancer

import "testing"

func TestGetImage(t *testing.T) {
	cases := []struct {
		name     string
		env      string
		expected string
	}{
		{
			name:     "unset uses default",
			env:      "",
			expected: Image,
		},
		{
			name:     "override",
			env:      "registry.example.com/envoyproxy/envoy:v1.36.2",
			expected: "registry.example.com/envoyproxy/envoy:v1.36.2",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv(ImageEnv, tc.env)
			if got := GetImage(); got != tc.expected {
				t.Errorf("expected %q, got %q", tc.expected, got)
			}
		})
	}
}
