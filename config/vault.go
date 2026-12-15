package config

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"unicode/utf8"

	"golang.org/x/crypto/scrypt"
	"golang.org/x/term"
)

// v1: magic | salt | nonce | authenticated ciphertext. The key never goes to disk.
const magic = "HDU-KC-v1\n"
const saltSize = 16

type vault struct {
	path string
	salt []byte
	cipher.AEAD
}

func openConfig(path string, raw, pass []byte) (*Config, error) {
	encrypted := bytes.HasPrefix(raw, []byte(magic))
	salt := make([]byte, saltSize)
	if encrypted {
		raw = raw[len(magic):]
		if len(raw) < saltSize {
			return nil, errors.New("加密配置不完整")
		}
		copy(salt, raw[:saltSize])
		raw = raw[saltSize:]
	} else if _, err := rand.Read(salt); err != nil {
		return nil, err
	}
	key, err := scrypt.Key(pass, salt, 1<<17, 8, 1, 32)
	if err != nil {
		return nil, err
	}
	defer clear(key)
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	if encrypted {
		n := aead.NonceSize()
		if len(raw) < n+aead.Overhead() {
			return nil, errors.New("加密配置不完整")
		}
		raw, err = aead.Open(nil, raw[:n], raw[n:], []byte(magic))
		if err != nil {
			return nil, errors.New("解锁失败，请检查口令和配置文件")
		}
		defer clear(raw)
	} else if raw == nil {
		raw = []byte(DefaultConfig)
	}
	var cfg Config
	if json.Unmarshal(raw, &cfg) != nil || cfg.Course == nil {
		return nil, errors.New("配置格式错误，请检查文件")
	}
	cfg.vault = &vault{path, salt, aead}
	return &cfg, nil
}

func Unlock() (*Config, error) {
	const path = "config.json"
	raw, err := os.ReadFile(path)
	if err != nil && !os.IsNotExist(err) {
		return nil, err
	}
	create := !bytes.HasPrefix(raw, []byte(magic))
	if create && raw != nil {
		fmt.Print("检测到旧版配置。输入 YES 将原文件替换为加密配置，其他输入取消：")
		var answer string
		fmt.Scanln(&answer)
		if answer != "YES" {
			return nil, errors.New("已取消，原文件未更改")
		}
	}
	prompt := func(label string) ([]byte, error) {
		fmt.Print(label)
		p, err := term.ReadPassword(int(os.Stdin.Fd()))
		fmt.Println()
		return p, err
	}
	label := "输入本地解锁口令："
	if create {
		label = "设置独立的本地口令（至少 12 个字符，遗忘后无法恢复，请勿使用学校密码）："
	}
	pass, err := prompt(label)
	if err != nil {
		return nil, errors.New("请在交互式终端输入口令")
	}
	defer clear(pass)
	if create {
		if utf8.RuneCount(pass) < 12 {
			return nil, errors.New("口令长度不足")
		}
		again, err := prompt("再次输入口令：")
		defer clear(again)
		if err != nil || !bytes.Equal(pass, again) {
			return nil, errors.New("两次口令不一致")
		}
	}
	cfg, err := openConfig(path, raw, pass)
	if err != nil {
		return nil, err
	}
	if create && raw != nil {
		if err = SaveConfig(cfg); err != nil {
			return nil, err
		}
	}
	return cfg, nil
}

func SaveConfig(cfg *Config) error {
	v := cfg.vault
	if v == nil {
		return errors.New("配置尚未解锁")
	}
	plain, err := json.Marshal(cfg)
	if err != nil {
		return err
	}
	defer clear(plain)
	nonce := make([]byte, v.NonceSize())
	if _, err = rand.Read(nonce); err != nil {
		return err
	}
	buf := append([]byte(magic), v.salt...)
	buf = append(buf, nonce...)
	buf = v.Seal(buf, nonce, plain, []byte(magic))
	f, err := os.CreateTemp(filepath.Dir(v.path), ".hdu-config-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if _, err = f.Write(buf); err == nil {
		err = f.Sync()
	}
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(f.Name(), v.path)
}
