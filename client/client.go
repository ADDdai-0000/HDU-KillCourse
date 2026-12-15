package client

import (
	"errors"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"strings"

	"github.com/cr4n5/HDU-KillCourse/config"

	"github.com/cr4n5/HDU-KillCourse/vars"
)

type ClientBodyConfig struct {
	XkkzId map[string]string
	Ccdm   string
	BhId   string
	JgId   string
	Xsbj   string
	Xz     string
	Mzm    string
	Xslbdm string
	Xbm    string
	ZyfxId string
	XqhId  string
}

// Client 客户端结构体
type Client struct {
	client           *http.Client
	ClientBodyConfig *ClientBodyConfig
	UserAgent        string
	NjdmIDXs         string
	ZyhIDXs          string
}

// NewClient 创建一个新的客户端
func NewClient(cfg *config.Config) *Client {
	// 创建一个cookie jar
	jar, _ := cookiejar.New(nil)
	userAgent := vars.DefaultUserAgent()
	if cfg != nil && cfg.UserAgent != "" {
		userAgent = cfg.UserAgent
	}
	return &Client{
		client: &http.Client{
			Jar: jar,
			CheckRedirect: func(req *http.Request, via []*http.Request) error {
				if req.URL.Scheme != "https" || len(via) >= 10 {
					return errors.New("拒绝非 HTTPS 或过多重定向")
				}
				return nil
			},
		},
		UserAgent: userAgent,
	}
}

func (c *Client) Get(url string, headers map[string]string) ([]byte, int, error) {
	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		return nil, 0, err
	}

	// 添加请求头
	req.Header.Set("User-Agent", c.UserAgent)
	for key, value := range headers {
		req.Header.Set(key, value)
	}

	if req.URL.Scheme != "https" {
		return nil, 0, errors.New("只允许 HTTPS 请求")
	}
	resp, err := c.client.Do(req)
	if err != nil {
		return nil, 0, errors.New("HTTPS 请求失败，请检查网络、证书或重定向")
	}
	defer resp.Body.Close()

	result, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, 0, err
	}

	return result, resp.StatusCode, nil
}

func (c *Client) Post(url string, formData string, headers map[string]string) ([]byte, int, error) {
	req, err := http.NewRequest("POST", url, strings.NewReader(formData))
	if err != nil {
		return nil, 0, err
	}

	// 添加请求头
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("User-Agent", c.UserAgent)
	for key, value := range headers {
		req.Header.Set(key, value)
	}

	if req.URL.Scheme != "https" {
		return nil, 0, errors.New("只允许 HTTPS 请求")
	}
	resp, err := c.client.Do(req)
	if err != nil {
		return nil, 0, errors.New("HTTPS 请求失败，请检查网络、证书或重定向")
	}
	defer resp.Body.Close()

	result, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, 0, err
	}

	return result, resp.StatusCode, nil
}

// SaveCookies 保存cookies
func (c *Client) SaveCookies(cfg *config.Config) error {
	if cfg.Cookies.Enabled != "1" {
		return nil
	}
	urlStr := "https://newjw.hdu.edu.cn/jwglxt"
	parsedURL, err := url.Parse(urlStr)
	if err != nil {
		return err
	}
	cookies := c.client.Jar.Cookies(parsedURL)
	for _, cookie := range cookies {
		if cookie.Name == "JSESSIONID" {
			cfg.Cookies.JSESSIONID = cookie.Value
		}
		if cookie.Name == "route" {
			cfg.Cookies.Route = cookie.Value
		}
	}
	// 保存配置文件
	err = config.SaveConfig(cfg)
	if err != nil {
		return err
	}

	return nil
}

// LoadCookies 加载cookies
func (c *Client) LoadCookies(cfg *config.Config) error {
	urlStr := "https://newjw.hdu.edu.cn/jwglxt"
	parsedURL, err := url.Parse(urlStr)
	if err != nil {
		return err
	}
	cookies := []*http.Cookie{
		{
			Name:  "JSESSIONID",
			Value: cfg.Cookies.JSESSIONID,
		},
		{
			Name:  "route",
			Value: cfg.Cookies.Route,
		},
	}
	c.client.Jar.SetCookies(parsedURL, cookies)

	return nil
}
