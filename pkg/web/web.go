package web

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"sync"
	"time"

	"github.com/cr4n5/HDU-KillCourse/config"
	"github.com/iancoleman/orderedmap"
)

//go:embed main.html
var htmlFile embed.FS

// 将 OrderedMap 转化为二维数组列表
func orderedMapToArrayList(omap *orderedmap.OrderedMap) [][]string {
	var result [][]string
	for _, key := range omap.Keys() {
		value, _ := omap.Get(key)
		result = append(result, []string{key, fmt.Sprint(value)})
	}
	return result
}

// 将二维数组列表转化为 OrderedMap
func arrayListToOrderedMap(arrayList [][]string) *orderedmap.OrderedMap {
	omap := orderedmap.New()
	for _, item := range arrayList {
		if len(item) == 2 {
			omap.Set(item[0], item[1])
		}
	}
	return omap
}

type WebConfig struct {
	CasLogin   config.CasLogin   `json:"cas_login"`
	NewjwLogin config.NewjwLogin `json:"newjw_login"`
	UserAgent  string            `json:"user_agent"`
	Cookies    config.Cookies    `json:"cookies"`
	Time       config.Time       `json:"time"`
	Course     [][]string        `json:"course"` // 使用二维数组列表来存储课程信息
	WaitCourse config.WaitCourse `json:"wait_course"`
	SmtpEmail  config.SmtpEmail  `json:"smtp_email"`
	StartTime  string            `json:"start_time"`
}

func publicConfig(c *config.Config) WebConfig {
	v := WebConfig{CasLogin: c.CasLogin, NewjwLogin: c.NewjwLogin, UserAgent: c.UserAgent,
		Cookies: c.Cookies, Time: c.Time, Course: orderedMapToArrayList(c.Course),
		WaitCourse: c.WaitCourse, SmtpEmail: c.SmtpEmail, StartTime: c.StartTime}
	v.CasLogin.Password = ""
	v.NewjwLogin.Password = ""
	v.SmtpEmail.Password = ""
	v.Cookies.JSESSIONID = ""
	v.Cookies.Route = ""
	return v
}

func merge(c *config.Config, v WebConfig) (config.Config, error) {
	next := *c
	if v.CasLogin.Username == c.CasLogin.Username && v.CasLogin.Password == "" {
		v.CasLogin.Password = c.CasLogin.Password
	}
	if v.NewjwLogin.Username == c.NewjwLogin.Username && v.NewjwLogin.Password == "" {
		v.NewjwLogin.Password = c.NewjwLogin.Password
	}
	if v.SmtpEmail.Username == c.SmtpEmail.Username && v.SmtpEmail.Host == c.SmtpEmail.Host && v.SmtpEmail.Password == "" {
		v.SmtpEmail.Password = c.SmtpEmail.Password
	}
	if v.Cookies.Enabled != "1" {
		v.Cookies = config.Cookies{Enabled: "0"}
	} else if v.Cookies.JSESSIONID == "" && v.Cookies.Route == "" && v.CasLogin == c.CasLogin && v.NewjwLogin == c.NewjwLogin && c.Cookies.Enabled == "1" {
		v.Cookies = c.Cookies
	}
	if len(v.Course) == 0 {
		return next, errors.New("请填写课程")
	}
	for _, row := range v.Course {
		if len(row) != 2 {
			return next, errors.New("课程格式错误")
		}
	}
	next.CasLogin = v.CasLogin
	next.NewjwLogin = v.NewjwLogin
	next.Cookies = v.Cookies
	next.SmtpEmail = v.SmtpEmail
	next.UserAgent = v.UserAgent
	next.Course = arrayListToOrderedMap(v.Course)
	next.Time = v.Time
	next.WaitCourse = v.WaitCourse
	next.StartTime = v.StartTime
	return next, next.Validate()
}

func editor(host, token string, cfg *config.Config, saved chan struct{}) http.Handler {
	var mu sync.Mutex
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		data, _ := htmlFile.ReadFile("main.html")
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Write(data)
	})
	mux.HandleFunc("GET /getConfig", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(publicConfig(cfg))
	})
	mux.HandleFunc("POST /saveConfig", func(w http.ResponseWriter, r *http.Request) {
		var v WebConfig
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&v) != nil {
			http.Error(w, "配置格式错误", 400)
			return
		}
		next, err := merge(cfg, v)
		if err != nil {
			http.Error(w, err.Error(), 400)
			return
		}
		if saveErr := config.SaveConfig(&next); saveErr != nil {
			http.Error(w, "无法加密保存配置", 500)
			return
		}
		*cfg = next
		w.WriteHeader(200)
		close(saved)
	})
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Content-Security-Policy", "default-src 'none'; connect-src 'self'; style-src 'unsafe-inline'; script-src 'unsafe-inline'; frame-ancestors 'none'; form-action 'none'; base-uri 'none'")
		origin := r.Header.Get("Origin")
		if r.Host != host || (origin != "" && origin != "http://"+host) || (r.URL.Path != "/" && subtle.ConstantTimeCompare([]byte(r.Header.Get("Authorization")), []byte("Bearer "+token)) != 1) {
			http.Error(w, "请使用本次启动的完整链接", 403)
			return
		}
		mu.Lock()
		defer mu.Unlock()
		select {
		case <-saved:
			http.Error(w, "编辑已结束", 410)
			return
		default:
		}
		mux.ServeHTTP(w, r)
	})
}

func listen() (net.Listener, error) { return net.Listen("tcp4", "127.0.0.1:0") }

func Edit(cfg *config.Config) error {
	var key [32]byte
	if _, err := rand.Read(key[:]); err != nil {
		return err
	}
	token := hex.EncodeToString(key[:])
	ln, err := listen()
	if err != nil {
		return err
	}
	defer ln.Close()
	host := ln.Addr().String()
	saved := make(chan struct{})
	srv := http.Server{Handler: editor(host, token, cfg, saved), ReadTimeout: 10 * time.Second, WriteTimeout: 10 * time.Second, IdleTimeout: 30 * time.Second}
	stopped := make(chan error, 1)
	go func() { stopped <- srv.Serve(ln) }()
	fmt.Printf("用浏览器打开下方完整链接，勿分享或截图。保存后关闭编辑，15 分钟后过期。\nhttp://%s/#%s\n", host, token)
	select {
	case <-saved:
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		return srv.Shutdown(ctx)
	case err := <-stopped:
		return err
	case <-time.After(15 * time.Minute):
		srv.Close()
		return errors.New("编辑超时，请重新启动")
	}
}
