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

package docker

import (
	"archive/tar"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeArchive(t *testing.T, manifest string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "image.tar")
	f, err := os.Create(path)
	if err != nil {
		t.Fatalf("create archive: %v", err)
	}
	defer f.Close()
	tw := tar.NewWriter(f)
	body := []byte(manifest)
	if err := tw.WriteHeader(&tar.Header{Name: "manifest.json", Size: int64(len(body)), Mode: 0o600}); err != nil {
		t.Fatalf("write archive header: %v", err)
	}
	if _, err := tw.Write(body); err != nil {
		t.Fatalf("write archive body: %v", err)
	}
	if err := tw.Close(); err != nil {
		t.Fatalf("close archive: %v", err)
	}
	return path
}

func TestGetArchiveTagsEmptyManifest(t *testing.T) {
	t.Parallel()
	for _, manifest := range []string{"[]", "null"} {
		path := writeArchive(t, manifest)
		tags, err := GetArchiveTags(path)
		if err == nil {
			t.Fatalf("manifest %q: expected an error, got tags %v", manifest, tags)
		}
		if !strings.Contains(err.Error(), "manifest.json") || !strings.Contains(err.Error(), path) {
			t.Errorf("manifest %q: error must name the archive and the manifest, got %v", manifest, err)
		}
	}
}

func TestGetArchiveTagsManifest(t *testing.T) {
	t.Parallel()
	path := writeArchive(t, `[{"RepoTags":["kindest/node:v1.0.0"]}]`)
	tags, err := GetArchiveTags(path)
	if err != nil {
		t.Fatalf("GetArchiveTags: %v", err)
	}
	if len(tags) != 1 || tags[0] != "kindest/node:v1.0.0" {
		t.Errorf("GetArchiveTags = %v, want [kindest/node:v1.0.0]", tags)
	}
}
