/*
Copyright 2018 The Kubernetes Authors.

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

package docker

import (
	"archive/tar"
	"bytes"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"
)

func TestGetArchiveTags(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name      string
		file      string
		data      string
		want      []string
		wantError bool
	}{
		{
			name: "single manifest entry",
			file: "manifest.json",
			data: `[{"RepoTags":["example:latest","example:v1"]}]`,
			want: []string{"example:latest", "example:v1"},
		},
		{
			name: "multiple manifest entries",
			file: "manifest.json",
			data: `[{"RepoTags":["example:v1"]},{"RepoTags":["example:v2"]}]`,
			want: []string{"example:v1"},
		},
		{
			name: "untagged image",
			file: "manifest.json",
			data: `[{"RepoTags":null}]`,
			want: []string{},
		},
		{
			name: "repositories",
			file: "repositories",
			data: `{"example":{"v1":"id"}}`,
			want: []string{"example:v1"},
		},
		{
			name:      "missing metadata",
			file:      "other.json",
			data:      "{}",
			wantError: true,
		},
		{
			name:      "invalid manifest",
			file:      "manifest.json",
			data:      "{}",
			wantError: true,
		},
		{
			name:      "empty manifest",
			file:      "manifest.json",
			data:      "[]",
			wantError: true,
		},
		{
			name:      "null manifest",
			file:      "manifest.json",
			data:      "null",
			wantError: true,
		},
	}

	for _, tc := range cases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			path := filepath.Join(t.TempDir(), "image.tar")
			var archive bytes.Buffer
			tw := tar.NewWriter(&archive)
			if err := tw.WriteHeader(&tar.Header{Name: tc.file, Mode: 0644, Size: int64(len(tc.data))}); err != nil {
				t.Fatal(err)
			}
			if _, err := tw.Write([]byte(tc.data)); err != nil {
				t.Fatal(err)
			}
			if err := tw.Close(); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, archive.Bytes(), 0600); err != nil {
				t.Fatal(err)
			}

			tags, err := GetArchiveTags(path)
			if tc.wantError {
				if err == nil {
					t.Fatalf("expected error, got tags %v", tags)
				}
				if tc.data == "[]" || tc.data == "null" {
					if !strings.Contains(err.Error(), "manifest.json") || !strings.Contains(err.Error(), strconv.Quote(path)) {
						t.Fatalf("expected error to identify the empty manifest and archive path, got %v", err)
					}
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(tags, tc.want) {
				t.Errorf("got tags %v, want %v", tags, tc.want)
			}
		})
	}
}
