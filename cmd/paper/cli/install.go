// Copyright 2026 The ourfruit Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package papercli

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"

	"github.com/urfave/cli/v3"
)

func newInstallCommand() *cli.Command {
	return &cli.Command{
		Name:  "install",
		Usage: "Install or update the CLI for this user / 为当前用户安装或更新客户端",
		Action: wrapAction(func(context.Context, *cli.Command) (any, string, error) {
			target, err := installPath()
			if err != nil {
				return nil, "", err
			}
			exe, err := os.Executable()
			if err != nil {
				return nil, "", err
			}
			if err := installCLI(exe, target); err != nil {
				return nil, "", err
			}
			message := "Installed / 已安装  " + target
			dir := filepath.Dir(target)
			if !slices.Contains(filepath.SplitList(os.Getenv("PATH")), dir) {
				message += "\nAdd to PATH for future terminals / 在新终端中使用请将此目录加入 PATH  " + dir
			}
			return map[string]string{"path": target}, message, nil
		}),
	}
}

func newUninstallCommand() *cli.Command {
	return &cli.Command{
		Name:  "uninstall",
		Usage: "Remove the installed CLI and keep your accounts and files / 卸载客户端，保留账号和文件",
		Action: wrapAction(func(context.Context, *cli.Command) (any, string, error) {
			target, err := installPath()
			if err != nil {
				return nil, "", err
			}
			if err := uninstallCLI(target); err != nil {
				return nil, "", err
			}
			return map[string]string{"path": target}, "Uninstalled / 已卸载  " + target, nil
		}),
	}
}

func installPath() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	name := "ourfruit"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	return filepath.Join(home, ".local", "bin", name), nil
}

func verifyInstallation(target string) error {
	unmanaged := &CLIError{Code: "unmanaged_install", Message: "Not an installed CLI or file has changed / 非安装版客户端或文件已变更  " + target, Exit: ExitConflict}
	stat, err := os.Lstat(target)
	if err != nil {
		return err
	}
	if !stat.Mode().IsRegular() {
		return unmanaged
	}
	record := target + ".install"
	info, err := os.Lstat(record)
	if err != nil || !info.Mode().IsRegular() || info.Size() != sha256.Size*2 {
		return unmanaged
	}
	receipt, err := os.ReadFile(record)
	if err != nil {
		return err
	}
	f, err := os.Open(target)
	if err != nil {
		return err
	}
	defer f.Close()
	hash := sha256.New()
	if _, err := io.Copy(hash, f); err != nil {
		return err
	}
	if hex.EncodeToString(hash.Sum(nil)) != string(receipt) {
		return unmanaged
	}
	return nil
}

func installCLI(source, target string) error {
	err := verifyInstallation(target)
	update := err == nil
	if !update && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	if !update {
		if _, err := os.Lstat(target + ".install"); !errors.Is(err, fs.ErrNotExist) {
			return &CLIError{Code: "file_exists", Message: "Existing installation record / 安装记录已存在  " + target + ".install", Exit: ExitConflict}
		}
	}
	src, err := os.Open(source)
	if err != nil {
		return err
	}
	defer src.Close()
	hash := sha256.New()
	if _, err := saveDownload(io.TeeReader(src, hash), target, update); err != nil {
		return err
	}
	if err := os.Chmod(target, 0o755); err != nil {
		return err
	}
	_, err = saveDownload(strings.NewReader(hex.EncodeToString(hash.Sum(nil))), target+".install", update)
	return err
}

func uninstallCLI(target string) error {
	if err := verifyInstallation(target); err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return errors.New("No installed CLI found / 未找到已安装的客户端")
		}
		return err
	}
	if err := removeCLI(target); err != nil {
		return err
	}
	return os.Remove(target + ".install")
}

func removeCLI(target string) error {
	if err := os.Remove(target); err == nil || runtime.GOOS != "windows" {
		return err
	}
	// Windows locks the running executable. Only clean up this copy after exit.
	pending := target + "." + rand.Text()
	if err := os.Rename(target, pending); err != nil {
		return err
	}
	shell := filepath.Join(os.Getenv("SystemRoot"), "System32", "WindowsPowerShell", "v1.0", "powershell.exe")
	cleanup := exec.Command(shell, "-NoProfile", "-NonInteractive", "-Command", fmt.Sprintf(
		"Wait-Process -Id %d -ErrorAction SilentlyContinue; Remove-Item -LiteralPath $env:OURFRUIT_UNINSTALL_FILE", os.Getpid()))
	cleanup.Env = append(os.Environ(), "OURFRUIT_UNINSTALL_FILE="+pending)
	if err := cleanup.Start(); err != nil {
		return errors.Join(err, os.Rename(pending, target))
	}
	return cleanup.Process.Release()
}
