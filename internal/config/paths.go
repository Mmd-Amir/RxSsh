// Package config resolves where RX SSH keeps its data on disk.
//
// Normal mode stores everything under %APPDATA%\RX SSH. Portable mode is
// enabled when a file named "portable" (or a folder named "data") exists next
// to the executable, or when RXSSH_PORTABLE=1; data then lives in <exe>\data.
package config

import (
	"errors"
	"os"
	"path/filepath"
)

const (
	AppName    = "RX SSH"
	AppID      = "rx-ssh-3b6f0f9e-7f1d-4b8e-9a8c-rxssh"
	dbFileName = "rxssh.db"
)

// Version is set at build time from wails.json (info.productVersion) by
// scripts\build.ps1 via -ldflags "-X rxssh/internal/config.Version=...".
var Version = "1.0.1"

type Paths struct {
	Root     string `json:"root"`
	DB       string `json:"db"`
	Logs     string `json:"logs"`
	Temp     string `json:"temp"`
	Backups  string `json:"backups"`
	WebView  string `json:"webview"`
	Portable bool   `json:"portable"`
}

// Resolve determines the data folders and creates them if needed.
func Resolve() (*Paths, error) {
	root, portable, err := rootDir()
	if err != nil {
		return nil, err
	}
	p := &Paths{
		Root:     root,
		DB:       filepath.Join(root, dbFileName),
		Logs:     filepath.Join(root, "logs"),
		Temp:     filepath.Join(root, "temp"),
		Backups:  filepath.Join(root, "backups"),
		WebView:  filepath.Join(root, "webview"),
		Portable: portable,
	}
	for _, d := range []string{p.Root, p.Logs, p.Temp, p.Backups, p.WebView} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			return nil, err
		}
	}
	return p, nil
}

var rootOverride string

// SetRoot fixes the data folder (used by the Android app, which passes its
// private files directory). Must be called before Resolve.
func SetRoot(dir string) { rootOverride = dir }

func rootDir() (string, bool, error) {
	if rootOverride != "" {
		return rootOverride, false, nil
	}
	exe, err := os.Executable()
	if err == nil {
		exeDir := filepath.Dir(exe)
		if os.Getenv("RXSSH_PORTABLE") == "1" || exists(filepath.Join(exeDir, "portable")) || isDir(filepath.Join(exeDir, "data")) {
			return filepath.Join(exeDir, "data"), true, nil
		}
	}
	base, err := os.UserConfigDir()
	if err != nil || base == "" {
		home, herr := os.UserHomeDir()
		if herr != nil {
			return "", false, errors.New("cannot determine application data folder")
		}
		base = home
	}
	return filepath.Join(base, AppName), false, nil
}

func exists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}

func isDir(p string) bool {
	st, err := os.Stat(p)
	return err == nil && st.IsDir()
}
