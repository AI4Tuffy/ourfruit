// Copyright 2014 The Gogs Authors. All rights reserved.
// Copyright 2016 The Gitea Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package cmd

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"unicode"

	asymkey_model "github.com/AI4Tuffy/ourfruit/models/asymkey"
	"github.com/AI4Tuffy/ourfruit/models/perm"
	repo_model "github.com/AI4Tuffy/ourfruit/models/repo"
	"github.com/AI4Tuffy/ourfruit/modules/git"
	"github.com/AI4Tuffy/ourfruit/modules/git/gitcmd"
	"github.com/AI4Tuffy/ourfruit/modules/log"
	"github.com/AI4Tuffy/ourfruit/modules/private"
	"github.com/AI4Tuffy/ourfruit/modules/process"
	repo_module "github.com/AI4Tuffy/ourfruit/modules/repository"
	"github.com/AI4Tuffy/ourfruit/modules/setting"

	"github.com/kballard/go-shellquote"
	"github.com/urfave/cli/v3"
)

func newServCommand() *cli.Command {
	return &cli.Command{
		Name:        "serv",
		Usage:       "(internal) Should only be called by SSH shell",
		Description: "Serv provides access auth for repositories",
		Hidden:      true, // Internal commands shouldn't be visible in help
		Before:      PrepareConsoleLoggerLevel(log.FATAL),
		Action:      runServ,
		Flags: []cli.Flag{
			&cli.BoolFlag{
				Name: "debug",
			},
		},
	}
}

func setup(ctx context.Context, debug bool) {
	if debug {
		setupConsoleLogger(log.TRACE, false, os.Stderr)
	} else {
		setupConsoleLogger(log.FATAL, false, os.Stderr)
	}
	setting.MustInstalled()
	if _, err := os.Stat(setting.RepoRootPath); err != nil {
		_ = fail(ctx, "Unable to access repository path", "Unable to access repository path %q, err: %v", setting.RepoRootPath, err)
		return
	}
	if err := git.InitSimple(); err != nil {
		_ = fail(ctx, "Failed to init git", "Failed to init git, err: %v", err)
	}
}

// fail prints message to stdout, it's mainly used for git serv and git hook commands.
// The output will be passed to git client and shown to user.
func fail(ctx context.Context, userMessage, logMsgFmt string, args ...any) error {
	if userMessage == "" {
		userMessage = "Internal Server Error (no specific error)"
	}

	// There appears to be a chance to cause a zombie process and failure to read the Exit status
	// if nothing is outputted on stdout.
	_, _ = fmt.Fprintln(os.Stdout, "")
	// add extra empty lines to separate our message from other git errors to get more attention
	_, _ = fmt.Fprintln(os.Stderr, "error:")
	_, _ = fmt.Fprintln(os.Stderr, "error:", userMessage)
	_, _ = fmt.Fprintln(os.Stderr, "error:")

	if logMsgFmt != "" {
		logMsg := fmt.Sprintf(logMsgFmt, args...)
		if !setting.IsProd {
			_, _ = fmt.Fprintln(os.Stderr, "ourfruit:", logMsg)
		}
		if unicode.IsPunct(rune(userMessage[len(userMessage)-1])) {
			logMsg = userMessage + " " + logMsg
		} else {
			logMsg = userMessage + ". " + logMsg
		}
		_ = private.SSHLog(ctx, true, logMsg)
	}
	return cli.Exit("", 1)
}

// handleCliResponseExtra handles the extra response from the cli sub-commands
// If there is a user message it will be printed to stdout
// If the command failed it will return an error (the error will be printed by cli framework)
func handleCliResponseExtra(extra private.ResponseExtra) error {
	if extra.UserMsg != "" {
		_, _ = fmt.Fprintln(os.Stdout, extra.UserMsg)
	}
	if extra.HasError() {
		return cli.Exit(extra.Error, 1)
	}
	return nil
}

// getAccessMode maps an SSH git verb to the access mode it requires, with
// ok=false for an unrecognised verb. Callers MUST reject the request when ok is
// false: AccessModeNone would otherwise pass the `userMode < mode` permission
// check in routers/private/serv.go and grant access.
func getAccessMode(verb string) (mode perm.AccessMode, ok bool) {
	switch verb {
	case git.CmdVerbUploadPack, git.CmdVerbUploadArchive:
		return perm.AccessModeRead, true
	case git.CmdVerbReceivePack:
		return perm.AccessModeWrite, true
	}
	return perm.AccessModeNone, false
}

func runServ(ctx context.Context, c *cli.Command) error {
	// FIXME: This needs to internationalised
	setup(ctx, c.Bool("debug"))

	if setting.SSH.Disabled {
		cprintln(c, "ourfruit: SSH has been disabled")
		return nil
	}

	if c.NArg() < 1 {
		if err := cli.ShowSubcommandHelp(c); err != nil {
			cprintf(c, "error showing subcommand help: %v\n", err)
		}
		return nil
	}

	defer func() {
		if err := recover(); err != nil {
			_ = fail(ctx, "Internal Server Error", "Panic: %v\n%s", err, log.Stack(2))
		}
	}()

	keys := strings.Split(c.Args().First(), "-")
	if len(keys) != 2 || keys[0] != "key" {
		return fail(ctx, "Key ID format error", "Invalid key argument: %s", c.Args().First())
	}
	keyID, err := strconv.ParseInt(keys[1], 10, 64)
	if err != nil {
		return fail(ctx, "Key ID parsing error", "Invalid key argument: %s", c.Args().Get(1))
	}

	cmd := os.Getenv("SSH_ORIGINAL_COMMAND")
	if len(cmd) == 0 {
		key, user, err := private.ServNoCommand(ctx, keyID)
		if err != nil {
			return fail(ctx, "Key check failed", "Failed to check provided key: %v", err)
		}
		var authSuccessMsg string
		switch key.Type {
		case asymkey_model.KeyTypePrincipal:
			authSuccessMsg = "Hi there! You've successfully authenticated with the SSH principal " + key.Content + "."
		default:
			authSuccessMsg = "Hi there, " + user.Name + "! You've successfully authenticated with the SSH key named " + key.Name + "."
		}
		_, _ = fmt.Fprintf(c.ErrWriter, "%s\n%s",
			authSuccessMsg,
			"ourfruit does not provide shell access. If this is unexpected, please setup ourfruit under another SSH user or use container to deploy.",
		)
		return nil
	} else if c.Bool("debug") {
		log.Debug("SSH_ORIGINAL_COMMAND: %s", os.Getenv("SSH_ORIGINAL_COMMAND"))
	}

	sshCmdArgs, err := shellquote.Split(cmd)
	if err != nil {
		return fail(ctx, "Error parsing arguments", "Failed to parse arguments: %v", err)
	}

	if len(sshCmdArgs) < 2 {
		return fail(ctx, "Too few arguments", "Too few arguments in cmd: %s", cmd)
	}

	var reqOwnerName, reqRepoName string
	{
		var ok bool
		reqRepoPath := strings.TrimPrefix(sshCmdArgs[1], "/")
		reqOwnerName, reqRepoName, ok = strings.Cut(reqRepoPath, "/")
		if !ok {
			return fail(ctx, "Invalid repository path", "Invalid repository path: %v", reqRepoPath)
		}
		reqRepoName = strings.TrimSuffix(reqRepoName, ".git")
	}

	if !repo_model.IsValidSSHAccessRepoName(reqRepoName) {
		return fail(ctx, "Invalid repo name", "Invalid repo name: %s", reqRepoName)
	}

	verb := sshCmdArgs[0]
	if verb == "git-lfs-authenticate" || verb == "git-lfs-transfer" {
		return fail(ctx, "Git LFS is not supported", "")
	}
	if !git.IsAllowedVerbForServe(verb) {
		return fail(ctx, "Unknown git command", "Unknown git command %s", verb)
	}

	requestedMode, ok := getAccessMode(verb)
	if !ok {
		return fail(ctx, "Unknown git command", "Unknown git command %s", verb)
	}

	results, extra := private.ServCommand(ctx, keyID, reqOwnerName, reqRepoName, requestedMode, verb)
	if extra.HasError() {
		return fail(ctx, extra.UserMsg, "ServCommand failed: %s", extra.Error)
	}

	var command *process.Cmd
	gitBinPath := filepath.Dir(gitcmd.GitExecutable) // e.g. /usr/bin
	gitBinVerb := filepath.Join(gitBinPath, verb)    // e.g. /usr/bin/git-upload-pack
	if _, err := os.Stat(gitBinVerb); err != nil {
		// if the command "git-upload-pack" doesn't exist, try to split "git-upload-pack" to use the sub-command with git
		// ps: Windows only has "git.exe" in the bin path, so Windows always uses this way
		verbFields := strings.SplitN(verb, "-", 2)
		if len(verbFields) == 2 {
			// use git binary with the sub-command part: "C:\...\bin\git.exe", "upload-pack", ...
			command = process.CommandContext(ctx, gitcmd.GitExecutable, verbFields[1], results.RepoStoragePath)
		}
	}
	if command == nil {
		// by default, use the verb (it has been checked above by allowedCommands)
		command = process.CommandContext(ctx, gitBinVerb, results.RepoStoragePath)
	}

	command.Dir = setting.RepoRootPath
	command.Stdout = os.Stdout
	command.Stdin = os.Stdin
	command.Stderr = os.Stderr
	command.Env = append(command.Env, os.Environ()...)
	command.Env = append(command.Env,
		repo_module.EnvRepoUsername+"="+results.OwnerName,
		repo_module.EnvRepoName+"="+results.RepoName,
		repo_module.EnvRepoID+"="+strconv.FormatInt(results.RepoID, 10),

		repo_module.EnvKeyID+"="+strconv.FormatInt(results.PublicKeyID, 10),

		repo_module.EnvPusherID+"="+strconv.FormatInt(results.UserID, 10),
		repo_module.EnvPusherName+"="+results.UserName,
		repo_module.EnvPusherEmail+"="+results.UserEmail,
		repo_module.EnvPusherExtDoerData+"="+results.UserExtDoerData,

		repo_module.EnvPRID+"="+strconv.Itoa(0),

		repo_module.EnvAppURL+"="+setting.AppURL,
	)
	// to avoid breaking, here only use the minimal environment variables for the "ourfruit serv" command.
	// it could be re-considered whether to use the same git.CommonGitCmdEnvs() as "git" command later.
	command.Env = append(command.Env, gitcmd.CommonCmdServEnvs()...)

	if err = command.Run(); err != nil {
		return fail(ctx, "Failed to execute git command", "Failed to execute git command: %v", err)
	}

	// Update user key activity.
	if results.PublicKeyID > 0 {
		if err = private.UpdatePublicKeyLastUsed(ctx, results.PublicKeyID, results.RepoID); err != nil {
			return fail(ctx, "Failed to update public key", "UpdatePublicKeyLastUsed: %v", err)
		}
	}

	return nil
}
