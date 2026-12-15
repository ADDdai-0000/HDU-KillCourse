package config

import (
	"errors"

	"github.com/iancoleman/orderedmap"
)

// Config 配置文件结构体
type Config struct {
	vault                   *vault
	CasLogin                `json:"cas_login"`
	NewjwLogin              `json:"newjw_login"`
	UserAgent               string `json:"user_agent"`
	Cookies                 `json:"cookies"`
	Time                    `json:"time"`
	Course                  *orderedmap.OrderedMap `json:"course"`
	WaitCourse              `json:"wait_course"`
	SmtpEmail               `json:"smtp_email"`
	StartTime               string `json:"start_time"`
	ClientBodyConfigEnabled string `json:"ClientBodyConfigEnabled,omitempty"`
	CrossGradeEnabled       string `json:"CrossGradeEnabled,omitempty"`
}

// CasLogin CAS 登录配置
type CasLogin struct {
	Username               string `json:"username"`
	Password               string `json:"password"`
	DingDingQrLoginEnabled string `json:"dingDingQrLoginEnabled"`
	Level                  string `json:"level"`
}

// NewjwLogin 新教务登录配置
type NewjwLogin struct {
	Username string `json:"username"`
	Password string `json:"password"`
	Level    string `json:"level"`
}

// Cookies Cookie 配置
type Cookies struct {
	JSESSIONID string `json:"JSESSIONID"`
	Route      string `json:"route"`
	Enabled    string `json:"enabled"`
}

// Time 学年学期配置
type Time struct {
	XueNian string `json:"XueNian"`
	XueQi   string `json:"XueQi"`
}

// WaitCourse 蹲课配置
type WaitCourse struct {
	Interval int    `json:"interval"`
	Enabled  string `json:"enabled"`
}

// SmtpEmail SMTP 邮件配置
type SmtpEmail struct {
	Host     string `json:"host"`
	Username string `json:"username"`
	Password string `json:"password"`
	To       string `json:"to"`
	Enabled  string `json:"enabled"`
}

// 默认配置文件
var DefaultConfig = `{
    "cas_login": {
        "username": "",
        "password": "",
        "dingDingQrLoginEnabled": "0",
        "level": "0"
    },
    "newjw_login": {
        "username": "",
        "password": "",
        "level": "1"
    },
	"user_agent": "",
    "cookies": {
        "JSESSIONID": "",
        "route": "",
        "enabled": "1"
    },
    "time": {
        "XueNian": "2024",
        "XueQi": "1"
    },
    "course": {},
    "wait_course": {
        "interval": 60,
        "enabled": "0"
    },
    "smtp_email": {
        "host": "smtp.qq.com",
        "username": "",
        "password": "",
        "to": "",
        "enabled": "0"
    },
    "start_time": "2024-07-25 12:00:00"
}`

// Validate 验证配置文件
func (cfg *Config) Validate() error {
	if cfg.CasLogin.DingDingQrLoginEnabled != "1" && (cfg.CasLogin.Username == "" || cfg.CasLogin.Password == "") && (cfg.NewjwLogin.Username == "" || cfg.NewjwLogin.Password == "") {
		return errors.New("用户名或密码为空")
	}
	if cfg.Time.XueNian == "" || cfg.Time.XueQi == "" {
		return errors.New("学年或学期为空")
	}
	if cfg.Course == nil || len(cfg.Course.Keys()) == 0 {
		return errors.New("课程为空")
	}
	// 校验课程信息 (2024-2025-1) 是否与学年学期匹配
	for _, k := range cfg.Course.Keys() {
		v, _ := cfg.Course.Get(k)
		if len(k) < 12 {
			return errors.New("课程信息格式错误: " + k)
		}
		if k[1:5] != cfg.Time.XueNian || k[11:12] != cfg.Time.XueQi {
			// k[1:5] 是学年，k[11:12] 是学期
			return errors.New("课程信息学年学期与配置不匹配: " + k)
		}
		if v != "0" && v != "1" {
			return errors.New("课程操作必须为 0 或 1: " + k)
		}
	}
	if cfg.WaitCourse.Interval == 0 && cfg.WaitCourse.Enabled == "1" {
		return errors.New("WaitCourse为空")
	}
	if cfg.SmtpEmail.Enabled == "1" {
		if cfg.SmtpEmail.Host == "" || cfg.SmtpEmail.Username == "" || cfg.SmtpEmail.Password == "" || cfg.SmtpEmail.To == "" {
			return errors.New("SmtpEmail为空")
		}
	}
	if cfg.WaitCourse.Enabled == "1" {
		if cfg.StartTime == "" {
			return errors.New("StartTime为空")
		}
	}

	return nil
}
