package main

import (
	"fmt"
	"time"
)

type entry struct {
	at          time.Time
	level, text string
}

type report func(level, format string, args ...any)

type outageStats struct {
	interruptions, attempts, verified int
	since                             time.Time
	measured, uptime, latency         time.Duration
	seenOnline, offline               bool
}

func (s *outageStats) beginLogin() {
	s.attempts++
	s.lost()
}

func (s *outageStats) lost() {
	if s.seenOnline && !s.offline {
		s.interruptions++
	}
	s.offline = true
}

func (s *outageStats) connected(afterLogin bool) string {
	recovered := s.offline
	s.seenOnline = true
	s.offline = false
	if afterLogin {
		s.verified++
		return "自动登录后已验证外网连通"
	}
	if recovered {
		return "网络已恢复，本轮未提交登录"
	}
	return "网络检测正常"
}

func elapsed(start time.Time) string {
	return fmt.Sprintf("%.2f 秒", time.Since(start).Seconds())
}

// A sample remains valid until the next observation or suspension.
func (s *outageStats) suspend(now time.Time) {
	if !s.since.IsZero() {
		d := now.Sub(s.since)
		s.measured += d
		if !s.offline {
			s.uptime += d
		}
		s.since = time.Time{}
	}
	s.latency = 0
}

func (s *outageStats) observe(now time.Time, latency time.Duration) {
	s.suspend(now)
	s.since = now
	s.latency = latency
}

func (s outageStats) caption(now, start, next time.Time, busy, compact bool) string {
	sec := int(now.Sub(start).Seconds())
	delay, rate, due := "--", "--", "--"
	if s.latency > 0 {
		delay = fmt.Sprintf("%dms", max(1, s.latency.Milliseconds()))
	}
	s.suspend(now) // Snapshot only. Do not advance the monitor's accounting.
	if s.measured > 0 {
		rate = fmt.Sprintf("%.1f%%", 100*float64(s.uptime)/float64(s.measured))
	}
	if busy {
		due = "检测中"
	} else if !next.IsZero() {
		due = fmt.Sprintf("%ds", (max(0, next.Sub(now))+time.Second-1)/time.Second)
	}
	format := "运行 %02d:%02d:%02d   |   在线率 %s   |   中断 %d次   |   重连 %d/%d   |   延迟 %s   |   下次 %s"
	if compact {
		format = "运行 %02d:%02d:%02d  在线率 %s  中断 %d  重连 %d/%d  延迟 %s  下次 %s"
	}
	return fmt.Sprintf(format, sec/3600, sec/60%60, sec%60, rate, s.interruptions, s.verified, s.attempts, delay, due)
}
