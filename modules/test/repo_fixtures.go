// Copyright 2026 The ourfruit Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package test

import (
	"archive/tar"
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// EnsureTestRepoFixturesDir extracts tests/gitea-repositories-meta.tar.gz into a cached temp directory and returns its path.
func EnsureTestRepoFixturesDir(repoRoot string) (string, error) {
	archivePath := filepath.Join(repoRoot, "tests", "gitea-repositories-meta.tar.gz")
	st, err := os.Stat(archivePath)
	if err != nil {
		return "", fmt.Errorf("EnsureTestRepoFixturesDir: %w", err)
	}

	cacheKey := fmt.Sprintf("%d-%d", st.Size(), st.ModTime().UnixNano())
	targetDir := filepath.Join(os.TempDir(), "ourfruit-repo-fixtures-"+cacheKey)
	sentinel := filepath.Join(targetDir, "user2", "repo1.git")
	if _, err := os.Stat(sentinel); err == nil {
		return targetDir, nil
	}

	tmpParent, err := os.MkdirTemp(os.TempDir(), "ourfruit-repo-fixtures-tmp-*")
	if err != nil {
		return "", fmt.Errorf("EnsureTestRepoFixturesDir: %w", err)
	}
	cleanupTmp := true
	defer func() {
		if cleanupTmp {
			_ = os.RemoveAll(tmpParent)
		}
	}()

	if err := extractTarGz(archivePath, tmpParent); err != nil {
		return "", fmt.Errorf("EnsureTestRepoFixturesDir: %w", err)
	}

	extracted := filepath.Join(tmpParent, "gitea-repositories-meta")
	if err := os.Rename(extracted, targetDir); err != nil {
		if _, statErr := os.Stat(sentinel); statErr == nil {
			return targetDir, nil
		}
		return "", fmt.Errorf("EnsureTestRepoFixturesDir: %w", err)
	}
	cleanupTmp = false
	_ = os.RemoveAll(tmpParent)
	return targetDir, nil
}

func extractTarGz(archivePath, destDir string) error {
	f, err := os.Open(archivePath)
	if err != nil {
		return fmt.Errorf("extractTarGz: %w", err)
	}
	defer f.Close()

	gz, err := gzip.NewReader(f)
	if err != nil {
		return fmt.Errorf("extractTarGz: %w", err)
	}
	defer gz.Close()

	tr := tar.NewReader(gz)
	cleanDest := filepath.Clean(destDir)
	for {
		hdr, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("extractTarGz: %w", err)
		}

		rel := filepath.Clean(filepath.FromSlash(hdr.Name))
		if rel == "." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
			return fmt.Errorf("extractTarGz: invalid archive entry %q", hdr.Name)
		}
		dst := filepath.Join(cleanDest, rel)

		switch hdr.Typeflag {
		case tar.TypeDir:
			if err := os.MkdirAll(dst, 0o755); err != nil {
				return fmt.Errorf("extractTarGz: %w", err)
			}
		case tar.TypeReg:
			if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
				return fmt.Errorf("extractTarGz: %w", err)
			}
			mode := os.FileMode(hdr.Mode) & 0o777
			if mode == 0 {
				mode = 0o644
			}
			out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, mode)
			if err != nil {
				return fmt.Errorf("extractTarGz: %w", err)
			}
			_, copyErr := io.Copy(out, tr)
			closeErr := out.Close()
			if copyErr != nil {
				return fmt.Errorf("extractTarGz: %w", copyErr)
			}
			if closeErr != nil {
				return fmt.Errorf("extractTarGz: %w", closeErr)
			}
		}
	}
}
