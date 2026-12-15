package config

import (
	"bytes"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestEncryptedMigration(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	pass := []byte("test only passphrase")
	legacy := bytes.ReplaceAll([]byte(DefaultConfig), []byte(`"password": ""`), []byte(`"password": "dummy-password"`))
	if err := os.WriteFile(path, legacy, 0644); err != nil {
		t.Fatal(err)
	}
	cfg, err := openConfig(path, legacy, pass)
	if err != nil {
		t.Fatal(err)
	}
	cfg.Course.Set("(2024-2025-1)-TEST-01", "1")
	cfg.Cookies.JSESSIONID = "dummy-session"
	cfg.Cookies.Route = "dummy-route"
	if err := SaveConfig(cfg); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range []string{"dummy-password", "dummy-session", "dummy-route", string(pass), "cas_login"} {
		if bytes.Contains(raw, []byte(s)) {
			t.Fatal("plaintext in saved config")
		}
	}
	info, err := os.Stat(path)
	if err != nil || runtime.GOOS != "windows" && info.Mode().Perm() != 0600 {
		t.Fatal("unexpected file permissions")
	}
	restored, err := openConfig(path, raw, pass)
	if err != nil || restored.CasLogin.Password != "dummy-password" || restored.Cookies != cfg.Cookies || len(restored.Course.Keys()) != 1 {
		t.Fatal("round trip failed", err)
	}
	if err := SaveConfig(restored); err != nil {
		t.Fatal(err)
	}
	again, err := os.ReadFile(path)
	if err != nil || bytes.Equal(raw, again) {
		t.Fatal("expected fresh nonce")
	}
	if _, err := openConfig(path, raw, []byte("wrong passphrase")); err == nil {
		t.Fatal("wrong password accepted")
	}
	raw[len(raw)-1] ^= 1
	if _, err := openConfig(path, raw, pass); err == nil {
		t.Fatal("modified ciphertext accepted")
	}
}

func TestPassphrasePolicy(t *testing.T) {
	for _, v := range []string{"       short         ", "12345678901234567890", "abcdefghijABCDEFGHIJ", "abcdefghijklmnopqrst", "重复重复重复重复重复重复重复重复重复重复"} {
		if checkNewPassphrase([]byte(v)) == nil {
			t.Error("accepted weak pattern")
		}
	}
	if err := checkNewPassphrase([]byte("orchid street lake cloud 52")); err != nil {
		t.Fatal(err)
	}
}

func TestRotateLegacyPassphrase(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	old := []byte("short-legacy")
	cfg, err := openConfig(path, nil, old)
	if err != nil {
		t.Fatal(err)
	}
	cfg.CasLogin.Password = "dummy-account-value"
	if err = SaveConfig(cfg); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	cfg, err = openConfig(path, raw, old)
	if err != nil {
		t.Fatal(err)
	}
	salt := cfg.vault.salt
	pass := []byte("new test passphrase with 25 chars")
	if err = cfg.rekey(pass); err != nil {
		t.Fatal(err)
	}
	raw, err = os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Equal(salt, cfg.vault.salt) {
		t.Fatal("salt reused")
	}
	if _, err = openConfig(path, raw, old); err == nil {
		t.Fatal("old password still works")
	}
	restored, err := openConfig(path, raw, pass)
	if err != nil || restored.CasLogin != cfg.CasLogin {
		t.Fatal("lost accounts after rotation", err)
	}
}
