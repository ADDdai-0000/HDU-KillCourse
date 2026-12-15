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

func deriveVault(path string, salt, pass []byte) (*vault, error) {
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
	return &vault{path, salt, aead}, nil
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
	v, err := deriveVault(path, salt, pass)
	if err != nil {
		return nil, err
	}
	if encrypted {
		n := v.NonceSize()
		if len(raw) < n+v.Overhead() {
			return nil, errors.New("加密配置不完整")
		}
		raw, err = v.Open(nil, raw[:n], raw[n:], []byte(magic))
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
	cfg.vault = v
	return &cfg, nil
}

const minPassphrase = 20

func checkNewPassphrase(pass []byte) error {
	p := bytes.TrimSpace(pass)
	if !utf8.Valid(p) || utf8.RuneCount(p) < minPassphrase {
		return fmt.Errorf("口令至少需要 %d 个字符，首尾空白不计入长度", minPassphrase)
	}
	folded := bytes.ToLower(p)
	defer clear(folded)
	for _, seq := range []string{"0123456789", "9876543210", "abcdefghijklmnopqrstuvwxyz", "zyxwvutsrqponmlkjihgfedcba", "qwertyuiopasdfghjklzxcvbnm"} {
		if bytes.Contains([]byte(seq+seq), folded) {
			return errors.New("请避免连续数字、字母或键盘顺序")
		}
	}
	// Reject short patterns even if the final repetition is incomplete.
	for n := 1; n <= len(folded)/2 && n <= 40; n++ {
		if bytes.Equal(folded[n:], folded[:len(folded)-n]) && utf8.RuneCount(folded[:n]) <= 10 {
			return errors.New("请避免重复相同的短词或字符")
		}
	}
	return nil
}

func prompt(label string) ([]byte, error) {
	fmt.Print(label)
	p, err := term.ReadPassword(int(os.Stdin.Fd()))
	fmt.Println()
	if err != nil {
		clear(p)
		return nil, errors.New("请在交互式终端输入口令")
	}
	return p, nil
}

func readPassphrase(create bool) ([]byte, error) {
	if !create {
		return prompt("输入本地解锁口令：")
	}
	pass, err := prompt(fmt.Sprintf("设置独立的本地口令（至少 %d 个字符，建议用密码管理器生成 24 位随机口令，勿使用学校密码）：", minPassphrase))
	if err != nil {
		return nil, err
	}
	if err = checkNewPassphrase(pass); err != nil {
		clear(pass)
		return nil, err
	}
	again, err := prompt("再次输入口令：")
	defer clear(again)
	if err != nil || !bytes.Equal(pass, again) {
		clear(pass)
		return nil, errors.New("两次口令不一致")
	}
	return pass, nil
}

func (cfg *Config) ChangePassphrase() error {
	pass, err := readPassphrase(true)
	if err != nil {
		return err
	}
	defer clear(pass)
	return cfg.rekey(pass)
}

func (cfg *Config) rekey(pass []byte) error {
	if cfg.vault == nil {
		return errors.New("配置尚未解锁")
	}
	salt := make([]byte, saltSize)
	if _, err := rand.Read(salt); err != nil {
		return err
	}
	next := *cfg
	v, err := deriveVault(cfg.vault.path, salt, pass)
	if err != nil {
		return err
	}
	next.vault = v
	if err = SaveConfig(&next); err != nil {
		return err
	}
	cfg.vault = v
	return nil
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
	pass, err := readPassphrase(create)
	if err != nil {
		return nil, err
	}
	defer clear(pass)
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
