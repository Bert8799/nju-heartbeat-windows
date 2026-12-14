package main

import (
	"strings"
	"testing"
	"time"
)

func TestOutageStats(t *testing.T) {
	var s outageStats
	s.lost()
	if s.interruptions != 0 {
		t.Fatal("startup offline counted")
	}
	s.connected(false)
	s.lost()
	s.lost()
	if s.interruptions != 1 {
		t.Fatal("consecutive failures must count once")
	}
	if s.connected(false) != "网络已恢复，本轮未提交登录" {
		t.Fatal("expected recovery without login")
	}
	s.beginLogin()
	s.beginLogin()
	if s.connected(true) != "自动登录后已验证外网连通" || s.interruptions != 2 {
		t.Fatal("expected second interruption with login")
	}
	if s.attempts != 2 || s.verified != 1 {
		t.Fatal("login attempts and verified recoveries must be separate")
	}
	if s.connected(false) != "网络检测正常" {
		t.Fatal("expected normal check")
	}
}

func TestMetrics(t *testing.T) {
	var s outageStats
	start := time.Unix(100, 0)
	s.observe(start, 0)
	s.connected(false)
	s.observe(start.Add(30*time.Second), 0)
	s.beginLogin()
	s.suspend(start.Add(40 * time.Second))
	now := start.Add(time.Minute)
	s.observe(now, 132*time.Millisecond)
	s.connected(true)
	got := s.caption(now, start, now.Add(850*time.Millisecond), false, false)
	for _, part := range []string{"00:01:00", "在线率 75.0%", "中断 1次", "重连 1/1", "延迟 132ms", "下次 1s"} {
		if !strings.Contains(got, part) {
			t.Fatal(got)
		}
	}
}
