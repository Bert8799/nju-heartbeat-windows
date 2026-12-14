package main

import (
	"context"
	"fmt"
	"time"

	"golang.org/x/sys/windows"
)

const (
	purple = iota
	grey
	yellow
	green
	red
)

// All mutable state belongs to the window thread. Each check has its own
// buffered channel so a canceled request cannot overwrite a later result.
type monitor struct {
	interval        int
	status, last    string
	stats           outageStats
	color           int
	paused, blocked bool
	next, retry     time.Time
	backoff         time.Duration
	cancel          context.CancelFunc
	results         chan checkEvent
}

func (m *monitor) show(color int, s string) {
	m.color, m.status = color, s
	if color == grey || color == purple {
		m.stats.suspend(time.Now())
		record(s)
	} else if s == rejected || s == loginFailed || s == unconfirmed {
		writeLog("ERROR", s)
	} else if color == red {
		writeLog("WARN", s)
	}
	updateIcon()
}

func (m *monitor) stop() {
	if m.cancel != nil {
		m.cancel()
		m.cancel = nil
	}
	m.results = nil
	m.next = time.Time{}
}

func (m *monitor) reset() {
	m.stop()
	m.paused = false
	m.blocked = false
	m.retry = time.Time{}
	m.backoff = 0
	m.start()
}

type checkEvent struct {
	line              entry
	result            string
	afterLogin        bool
	duration, latency time.Duration
}

func (m *monitor) start() {
	if m.paused || m.blocked || m.results != nil {
		return
	}
	m.next = time.Time{}
	a, err := loadAccount()
	if err == windows.ERROR_NOT_FOUND {
		m.show(purple, "未配置，请打开账号设置")
		return
	}
	if err != nil || a.Username == "" || a.Password == "" {
		m.stats.suspend(time.Now())
		m.next = time.Now().Add(time.Minute)
		m.show(red, "读取凭据失败")
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	ch := make(chan checkEvent, 32)
	m.results, m.cancel = ch, cancel
	retry := m.retry
	// Keep the last confirmed online state until a probe detects a change.
	if m.color != green {
		m.show(yellow, "正在检测")
	}
	go func() {
		send := func(ev checkEvent) {
			select {
			case ch <- ev:
			case <-ctx.Done():
			}
		}
		log := func(level, format string, args ...any) {
			send(checkEvent{line: entry{time.Now(), level, fmt.Sprintf(format, args...)}})
		}
		start := time.Now()
		log("DEBUG", "开始检测")
		var latency time.Duration
		check := func() string {
			t := time.Now()
			result := probe(ctx, log)
			latency = time.Since(t)
			return result
		}
		result := check()
		attempted := false
		if result == portal {
			log("WARN", "检测到南大认证页面")
			if !time.Now().Before(retry) {
				attempted = true
				send(checkEvent{result: portal})
				log("INFO", "开始自动登录")
				result = login(ctx, a, log, check)
			} else {
				result = "等待重试登录，最早 " + retry.Format("15:04:05")
			}
		}
		send(checkEvent{result: result, afterLogin: attempted, duration: time.Since(start), latency: latency})
	}()
}

func (m *monitor) tick() {
	now := time.Now()
	if m.results == nil {
		if !m.next.IsZero() && !now.Before(m.next) {
			m.start()
		}
		return
	}
	for {
		select {
		case ev := <-m.results:
			if ev.result == "" {
				appendEntry(ev.line)
				continue
			}
			if ev.result == portal {
				m.stats.observe(now, 0)
				m.stats.beginLogin()
				m.show(yellow, "正在登录并验证")
				continue
			}
			m.finish(now, ev)
			return
		default:
			return
		}
	}
}

func (m *monitor) finish(now time.Time, ev checkEvent) {
	m.stop()
	m.stats.observe(now, ev.latency)
	m.last = now.Format("15:04:05")
	m.next = now.Add(time.Duration(m.interval) * time.Second)
	if ev.result == online {
		m.backoff = 0
		m.retry = time.Time{}
		writeLog("OK", fmt.Sprintf("%s，本轮耗时 %.2f 秒", m.stats.connected(ev.afterLogin), ev.duration.Seconds()))
		m.show(green, online)
		return
	}
	m.stats.lost()
	m.show(red, ev.result)
	switch ev.result {
	case rejected:
		m.stats.suspend(now)
		m.blocked = true
		m.next = time.Time{}
	case loginFailed, unconfirmed:
		m.backoff = min(30*time.Minute, max(2*m.backoff, 2*time.Minute))
		m.retry = now.Add(m.backoff)
		record("暂停提交登录，最早于 " + m.retry.Format("15:04:05") + " 重试，期间继续检测网络")
	}
}

func (m *monitor) wake() {
	if !m.paused && !m.blocked {
		m.stop()
		m.stats.suspend(time.Now())
		m.next = time.Now().Add(3 * time.Second)
		record("系统唤醒，3 秒后检测网络")
		m.show(yellow, "等待网络恢复")
	}
}
