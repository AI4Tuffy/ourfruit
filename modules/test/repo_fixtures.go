// Copyright 2026 The ourfruit Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package test

import (
	"archive/tar"
	"compress/gzip"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// EnsureTestRepoFixturesDir extracts tests/gitea-repositories-meta.tar.gz into a cached temp directory and returns its path.
func EnsureTestRepoFixturesDir(repoRoot string) (string, error) {
	dir, err := ExtractFixtureArchive(filepath.Join(repoRoot, "tests", "gitea-repositories-meta.tar.gz"))
	if err != nil {
		return "", fmt.Errorf("EnsureTestRepoFixturesDir: %w", err)
	}
	return filepath.Join(dir, "gitea-repositories-meta"), nil
}

// GitTestReposDir returns the extracted modules/git/tests/repos.tar.gz fixture directory, usable from any package's tests.
func GitTestReposDir() (string, error) {
	_, file, _, _ := runtime.Caller(0)
	dir, err := ExtractFixtureArchive(filepath.Join(filepath.Dir(file), "..", "git", "tests", "repos.tar.gz"))
	if err != nil {
		return "", fmt.Errorf("GitTestReposDir: %w", err)
	}
	return filepath.Join(dir, "repos"), nil
}

// ExtractFixtureArchive extracts a .tar.gz fixture archive once into a temp directory shared by test runs and returns that directory.
// The cache key includes the archive size and mtime, so an updated archive is extracted again.
func ExtractFixtureArchive(archivePath string) (string, error) {
	absPath, err := filepath.Abs(archivePath)
	if err != nil {
		return "", fmt.Errorf("ExtractFixtureArchive: %w", err)
	}
	st, err := os.Stat(absPath)
	if err != nil {
		return "", fmt.Errorf("ExtractFixtureArchive: %w", err)
	}

	pathHash := sha256.Sum256([]byte(absPath))
	cacheKey := fmt.Sprintf("%x-%d-%d", pathHash[:6], st.Size(), st.ModTime().UnixNano())
	targetDir := filepath.Join(os.TempDir(), "ourfruit-fixtures-"+cacheKey)
	if _, err := os.Stat(targetDir); err == nil {
		return targetDir, nil
	}

	tmpDir, err := os.MkdirTemp(os.TempDir(), "ourfruit-fixtures-tmp-*")
	if err != nil {
		return "", fmt.Errorf("ExtractFixtureArchive: %w", err)
	}
	if err := extractTarGz(absPath, tmpDir); err != nil {
		_ = os.RemoveAll(tmpDir)
		return "", fmt.Errorf("ExtractFixtureArchive: %w", err)
	}
	// rename is atomic, so an existing targetDir is always complete; a concurrent run may have won the race
	if err := os.Rename(tmpDir, targetDir); err != nil {
		_ = os.RemoveAll(tmpDir)
		if _, statErr := os.Stat(targetDir); statErr == nil {
			return targetDir, nil
		}
		return "", fmt.Errorf("ExtractFixtureArchive: %w", err)
	}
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
