// Copyright 2026 The ourfruit Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package papercli

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/AI4Tuffy/ourfruit/modules/json"
	"github.com/AI4Tuffy/ourfruit/modules/process"
	api "github.com/AI4Tuffy/ourfruit/modules/structs"

	"github.com/urfave/cli/v3"
	"github.com/zalando/go-keyring"
	"golang.org/x/oauth2"
)

const keyringName = "ourfruit CLI"

type accountConfig struct {
	Site   string
	Active map[string]string
}

type loginSecret struct {
	ClientID string
	Token    *oauth2.Token
	Scopes   []string
}

func authError(message string) error {
	return &CLIError{Code: "auth", Message: message, Exit: ExitAuth}
}

func accounts(cmd *cli.Command) (*accountConfig, string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return nil, "", err
	}
	path := filepath.Join(dir, "ourfruit", "accounts.json")
	a := &accountConfig{}
	data, err := os.ReadFile(path)
	if err == nil {
		err = json.Unmarshal(data, a)
	}
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, "", err
	}
	if a.Active == nil {
		a.Active = map[string]string{}
	}
	if site := cmd.String("url"); site != "" {
		a.Site = strings.TrimRight(strings.TrimSpace(site), "/")
	} else if a.Site == "" {
		a.Site = api.DefaultCLISite
	}
	return a, path, nil
}

func (a *accountConfig) save(path string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	data, err := json.Marshal(a)
	if err != nil {
		return err
	}
	_, err = saveDownload(strings.NewReader(string(data)), path, true)
	return err
}

func (a *accountConfig) key() string { return a.Site + "#" + a.Active[a.Site] }

func (a *accountConfig) secret() (*loginSecret, error) {
	value, err := keyring.Get(keyringName, a.key())
	var s loginSecret
	if err != nil || json.Unmarshal([]byte(value), &s) != nil || s.Token == nil || s.ClientID == "" {
		return nil, authError("Unlock the system keyring or run ourfruit auth login / 请解锁系统密钥环或重新登录")
	}
	return &s, nil
}

func (a *accountConfig) store(s *loginSecret) error {
	b, err := json.Marshal(s)
	if err != nil {
		return err
	}
	if err = keyring.Set(keyringName, a.key(), string(b)); err != nil {
		return authError("Cannot save login in the system keyring / 无法将登录信息保存到系统密钥环，请解锁后重试")
	}
	return nil
}

func oauthConfig(c *Client, id string) oauth2.Config {
	return oauth2.Config{
		ClientID: id, Endpoint: oauth2.Endpoint{AuthURL: c.BaseURL + "/login/oauth/authorize", TokenURL: c.BaseURL + "/login/oauth/access_token", AuthStyle: oauth2.AuthStyleInParams},
		Scopes: []string{"write:user", "write:repository", "write:issue"},
	}
}

func sessionClient(ctx context.Context, cmd *cli.Command) (*Client, error) {
	if token := cmd.String("token"); token != "" {
		return NewClient(cmd.String("url"), token, cmd.Duration("timeout"))
	}
	a, _, err := accounts(cmd)
	if err != nil {
		return nil, err
	}
	c, err := NewClient(a.Site, "", cmd.Duration("timeout"))
	if err != nil || a.Active[a.Site] == "" {
		return c, err
	}
	s, err := a.secret()
	if err != nil {
		return nil, err
	}
	if !s.Token.Valid() {
		cfg := oauthConfig(c, s.ClientID)
		s.Token, err = cfg.TokenSource(context.WithValue(ctx, oauth2.HTTPClient, c.HTTP), s.Token).Token()
		if err != nil {
			return nil, authError("Cannot refresh login. Run ourfruit auth login / 登录续期失败，请重新登录")
		}
		if err = a.store(s); err != nil {
			return nil, err
		}
	}
	c.OAuth, c.Token, c.Scopes = true, s.Token.AccessToken, s.Scopes
	return c, nil
}

func NewAuthCommand() *cli.Command {
	return newGroup("auth", "Sign in with your browser / 浏览器授权登录",
		&cli.Command{Name: "login", Usage: "Sign in to an ourfruit site / 登录 ourfruit 站点", Flags: []cli.Flag{
			&cli.BoolFlag{Name: "no-browser", Usage: "Print the link without opening it / 仅显示授权链接"},
			&cli.BoolFlag{Name: "organization", Usage: "Request organization access / 申请组织权限"},
		}, Action: wrapAction(login)},
		newStatusCommand(),
		&cli.Command{Name: "switch", ArgsUsage: "<@login>", Usage: "Switch saved accounts / 切换已登录账号", Action: wrapAction(changeLogin)},
		&cli.Command{Name: "logout", Usage: "Remove the local login / 清除本机登录", Action: wrapAction(changeLogin)})
}

func changeLogin(_ context.Context, cmd *cli.Command) (any, string, error) {
	if cmd.String("token") != "" {
		return nil, "", authError("Unset OURFRUIT_TOKEN first / 请先取消令牌环境变量")
	}
	a, path, err := accounts(cmd)
	if err != nil {
		return nil, "", err
	}
	name := a.Active[a.Site]
	if cmd.Name == "switch" {
		arg, err := requireSingleArg(cmd, "login")
		if err != nil {
			return nil, "", err
		}
		name = strings.TrimPrefix(arg, "@")
		a.Active[a.Site] = name
		if _, err := a.secret(); err != nil {
			return nil, "", err
		}
	} else {
		if name == "" {
			return nil, "", authError("No saved login / 没有已保存的登录")
		}
		if err := keyring.Delete(keyringName, a.key()); err != nil && !errors.Is(err, keyring.ErrNotFound) {
			return nil, "", authError("Unlock your keyring to sign out / 请先解锁密钥环再退出")
		}
		delete(a.Active, a.Site)
	}
	if err := a.save(path); err != nil {
		return nil, "", err
	}
	message := "Switched to / 已切换到 "
	if cmd.Name == "logout" {
		message = "Signed out locally / 已在本机退出 "
	}
	return map[string]string{"url": a.Site, "login": name}, message + "@" + name + "  " + a.Site, nil
}

func openBrowser(ctx context.Context, link string) {
	name, args := "xdg-open", []string{link}
	switch runtime.GOOS {
	case "darwin":
		name = "open"
	case "windows":
		name, args = "rundll32", []string{"url.dll,FileProtocolHandler", link}
	}
	_ = process.CommandContext(ctx, name, args...).Run()
}

func login(ctx context.Context, cmd *cli.Command) (any, string, error) {
	if cmd.String("token") != "" {
		return nil, "", authError("Unset OURFRUIT_TOKEN first / 请先取消令牌环境变量")
	}
	a, path, err := accounts(cmd)
	if err != nil {
		return nil, "", err
	}
	c, err := NewClient(a.Site, "", cmd.Duration("timeout"))
	if err != nil {
		return nil, "", err
	}
	u, _ := url.Parse(c.BaseURL)
	if u.Scheme != "https" && u.Hostname() != "localhost" && !net.ParseIP(u.Hostname()).IsLoopback() {
		return nil, "", authError("Use HTTPS outside localhost / 非本机站点请使用 HTTPS")
	}
	var info api.CLIInfo
	if err = c.doJSON(ctx, http.MethodGet, "/api/v1/cli", nil, &info); err != nil {
		return nil, "", err
	}
	if info.OAuthClientID == "" {
		return nil, "", authError("CLI OAuth is not enabled here / 此站点未启用 CLI 授权")
	}
	cfg := oauthConfig(c, info.OAuthClientID)
	if cmd.Bool("organization") {
		cfg.Scopes = append(cfg.Scopes, "write:organization")
	}
	token, err := browserGrant(ctx, c, &cfg, func(link string) {
		_, _ = fmt.Fprintln(cmd.Root().ErrWriter, "Open in your browser / 请在本机浏览器授权\n"+link)
		if !cmd.Bool("no-browser") {
			go openBrowser(ctx, link)
		}
	})
	if err != nil {
		return nil, "", err
	}
	c.Token, c.OAuth = token.AccessToken, true
	var me api.User
	if err = c.doJSON(ctx, http.MethodGet, "/api/v1/user", nil, &me); err != nil {
		return nil, "", err
	}
	if me.UserName == "" {
		return nil, "", authError("Missing account / 站点未返回账号")
	}
	scopes := cfg.Scopes
	if scope, ok := token.Extra("scope").(string); ok && scope != "" {
		scopes = strings.Fields(scope)
	}
	a.Active[a.Site] = me.UserName
	if err = a.store(&loginSecret{ClientID: info.OAuthClientID, Token: token, Scopes: scopes}); err != nil {
		return nil, "", err
	}
	if err = a.save(path); err != nil {
		return nil, "", err
	}
	return statusInfo{URL: a.Site, Login: me.UserName, Authenticated: true, ServerVersion: info.ServerVersion, Scopes: scopes}, "Signed in / 已登录 @" + me.UserName + "  " + a.Site, nil
}

func browserGrant(ctx context.Context, c *Client, cfg *oauth2.Config, show func(string)) (*oauth2.Token, error) {
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	cfg.RedirectURL = "http://" + ln.Addr().String() + "/oauth/callback"
	state, verifier := rand.Text(), oauth2.GenerateVerifier()
	result := make(chan string, 1)
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		if r.Method != http.MethodGet || r.Host != ln.Addr().String() || r.URL.Path != "/oauth/callback" || r.URL.Query().Get("state") != state {
			http.Error(w, "Invalid callback / 无效的登录回调", http.StatusBadRequest)
			return
		}
		code := r.URL.Query().Get("code")
		if r.URL.Query().Has("error") {
			code = ""
		}
		_, _ = fmt.Fprintln(w, "Return to your terminal to check login. You can close this tab.\n请返回终端查看登录结果。可以关闭此标签页。")
		select {
		case result <- code:
		default:
		}
	})
	srv := &http.Server{Handler: handler, ReadHeaderTimeout: 5 * time.Second, WriteTimeout: 10 * time.Second}
	failed := make(chan error, 1)
	go func() { failed <- srv.Serve(ln) }()
	defer srv.Close()
	ctx, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()
	show(cfg.AuthCodeURL(state, oauth2.S256ChallengeOption(verifier)))
	select {
	case <-ctx.Done():
		return nil, authError("Login canceled or timed out / 登录已取消或超时")
	case err := <-failed:
		return nil, err
	case code := <-result:
		shutdown, stop := context.WithTimeout(ctx, time.Second)
		defer stop()
		_ = srv.Shutdown(shutdown)
		if code == "" {
			return nil, authError("Authorization declined / 授权已取消")
		}
		token, err := cfg.Exchange(context.WithValue(ctx, oauth2.HTTPClient, c.HTTP), code, oauth2.VerifierOption(verifier))
		if err != nil {
			return nil, authError("OAuth exchange failed / 授权失败，请重新登录")
		}
		return token, nil
	}
}
