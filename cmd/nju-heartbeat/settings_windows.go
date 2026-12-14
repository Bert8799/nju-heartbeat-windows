package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"golang.org/x/sys/windows/registry"
)

const runKey = `Software\Microsoft\Windows\CurrentVersion\Run`

var intervals = []int{30, 60, 120, 300, 600}
var dir, logPath, configPath string

type config struct {
	Interval int `json:"interval"`
}

func initFiles() int {
	base, err := os.UserCacheDir()
	if err != nil {
		return 120
	}
	dir = filepath.Join(base, appName)
	if os.MkdirAll(dir, 0700) != nil {
		return 120
	}
	logPath = filepath.Join(dir, "heartbeat.log")
	configPath = filepath.Join(dir, "config.json")
	var cfg config
	data, _ := os.ReadFile(configPath)
	if json.Unmarshal(data, &cfg) == nil {
		for _, n := range intervals {
			if cfg.Interval == n {
				return n
			}
		}
	}
	return 120
}

func saveInterval(n int) error {
	b, _ := json.Marshal(config{n})
	return os.WriteFile(configPath, b, 0600)
}

func record(message string)          { writeLog("INFO", message) }
func writeLog(level, message string) { appendEntry(entry{time.Now(), level, message}) }

// Called only by the window thread, including events drained by monitor.tick.
func appendEntry(e entry) {
	history = append(history, e)
	if len(history) > 1000 {
		history = history[1:]
	}
	displayEntry(e)
	if e.level == "DEBUG" && !details {
		return
	}

	if logPath == "" {
		return
	}
	if info, err := os.Stat(logPath); err == nil && info.Size() >= 1<<20 {
		if os.Rename(logPath, logPath+".1") != nil {
			return
		}
	}
	f, err := os.OpenFile(logPath, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0600)
	if err == nil {
		defer f.Close()
		fmt.Fprintln(f, e.at.Format(time.DateTime), e.level, e.text)
	}
}

func autoStart() bool {
	key, err := registry.OpenKey(registry.CURRENT_USER, runKey, registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	defer key.Close()
	_, _, err = key.GetStringValue(appName)
	return err == nil
}

func setAutoStart(enabled bool) error {
	key, _, err := registry.CreateKey(registry.CURRENT_USER, runKey, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer key.Close()
	if !enabled {
		return key.DeleteValue(appName)
	}
	path, err := os.Executable()
	if err != nil {
		return err
	}
	return key.SetStringValue(appName, `"`+path+`"`)
}
