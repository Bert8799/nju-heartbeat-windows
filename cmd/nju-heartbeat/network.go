package main

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"strings"
	"time"
)

const (
	online      = "网络已连接"
	portal      = "需要校园网认证"
	rejected    = "凭据被拒绝，请重新设置账号"
	loginFailed = "登录失败"
	unconfirmed = "登录后仍未连通"
)

type account struct{ Username, Password string }

func probe(ctx context.Context, log report) string {
	start := time.Now()
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	if ips, err := net.DefaultResolver.LookupIP(ctx, "ip4", "www.baidu.com"); err != nil || len(ips) == 0 {
		return "DNS 解析失败"
	}
	log("DEBUG", "DNS 解析成功，耗时 %s", elapsed(start))
	req, _ := http.NewRequestWithContext(ctx, "GET", "http://www.baidu.com/", nil)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return "网络请求失败"
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return "读取响应失败"
	}
	log("DEBUG", "连通性检测 HTTP %d，累计耗时 %s", resp.StatusCode, elapsed(start))
	body = bytes.ToLower(body)
	if bytes.Contains(body, []byte("p.nju.edu.cn")) && bytes.Contains(body, []byte("authentication is required")) {
		return portal
	}
	if resp.StatusCode == 200 && bytes.Contains(body, []byte("baidu")) {
		return online
	}
	return "未知网络响应"
}

func login(ctx context.Context, a account, log report, check func() string) string {
	start := time.Now()
	data, _ := json.Marshal(map[string]string{"username": a.Username, "password": a.Password, "domain": "default"})
	req, _ := http.NewRequestWithContext(ctx, "POST", "https://p.nju.edu.cn/api/portal/v1/login", bytes.NewReader(data))
	req.Header.Set("Content-Type", "application/json")
	client := http.Client{Timeout: 10 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := client.Do(req)
	if err != nil {
		return loginFailed
	}
	defer resp.Body.Close()
	log("INFO", "登录接口 HTTP %d，耗时 %s", resp.StatusCode, elapsed(start))
	b, err := io.ReadAll(io.LimitReader(resp.Body, 65536))
	if err != nil {
		return loginFailed
	}
	var result struct{ Message, Msg, Error string }
	_ = json.Unmarshal(b, &result)
	message := strings.ToLower(string(b) + " " + result.Message + " " + result.Msg + " " + result.Error)
	for _, marker := range []string{"密码错误", "密码不正确", "密码有误", "invalid password", "incorrect password", "invalid credentials"} {
		if strings.Contains(message, marker) {
			return rejected
		}
	}
	if resp.StatusCode == 401 {
		return rejected
	}
	if resp.StatusCode != 200 {
		return loginFailed
	}
	for i := 1; i <= 3; i++ {
		select {
		case <-ctx.Done():
			return loginFailed
		case <-time.After(5 * time.Second):
		}
		result := check()
		log("INFO", "登录后复查 %d/3，%s", i, result)
		if result == online {
			return online
		}
	}
	return unconfirmed
}
