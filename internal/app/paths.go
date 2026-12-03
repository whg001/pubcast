package app

import (
	"os"
	"path/filepath"
	"strings"

	"pubcast/internal/platform"
)

func ConfigDir() string {
	if p := os.Getenv("PUBCAST_CONFIG_DIR"); p != "" {
		return p
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return ".config/pubcast"
	}
	return filepath.Join(home, ".config", "pubcast")
}

func DefaultCookiePath() string {
	if p := os.Getenv("PUBCAST_COOKIE"); p != "" {
		return p
	}
	return filepath.Join(ConfigDir(), "bilibili.json")
}

func AccountCookiePath(platformName, accountName string) string {
	norm := platform.Normalize(platformName)
	acc := normalizeAccount(accountName)
	if norm == platform.Bilibili && acc == "default" {
		return DefaultCookiePath()
	}
	return filepath.Join(ConfigDir(), "accounts", norm, acc+".json")
}

func ProfileDir(platformName, accountName string) string {
	norm := platform.Normalize(platformName)
	acc := normalizeAccount(accountName)
	return filepath.Join(ConfigDir(), "profiles", norm, acc)
}

func DebugDir() string {
	return filepath.Join(ConfigDir(), "debug")
}

func ResolveAccount(platformName, accountName, cookiePath, cdpURL, proxy string, headless bool, threads int) platform.Account {
	norm := platform.Normalize(platformName)
	acc := normalizeAccount(accountName)
	if cookiePath == "" {
		cookiePath = AccountCookiePath(norm, acc)
	}
	if cdpURL == "" {
		cdpURL = strings.TrimSpace(os.Getenv("PUBCAST_CDP_URL"))
	}
	if proxy == "" {
		proxy = strings.TrimSpace(os.Getenv("PUBCAST_PROXY"))
	}
	if threads <= 0 {
		threads = DefaultThreads
	}
	return platform.Account{
		Platform:   norm,
		Name:       acc,
		ProfileDir: ProfileDir(norm, acc),
		CookiePath: cookiePath,
		CDPURL:     cdpURL,
		Proxy:      proxy,
		Headless:   headless,
		DebugDir:   DebugDir(),
		Threads:    threads,
	}
}

func normalizeAccount(name string) string {
	name = strings.TrimSpace(name)
	if name == "" {
		return "default"
	}
	return name
}
