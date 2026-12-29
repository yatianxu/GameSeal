// Copyright 2026 The GameSeal Authors
// SPDX-License-Identifier: Apache-2.0

package server

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sync"
	"time"
)

var (
	reRedactKey   = regexp.MustCompile(`gsk_v1_[0-9a-fA-F]{64}`)
	reRedactToken = regexp.MustCompile(`(?i)(token[=:]\s*)[0-9a-fA-F]{32}`)
)

// LogEntry is a single structured runtime or error log record.
type LogEntry struct {
	ID      int64  `json:"id"`
	Time    string `json:"time"`
	Level   string `json:"level"`  // info | warn | error
	Source  string `json:"source"` // server | api | client
	Message string `json:"message"`
	Detail  string `json:"detail,omitempty"`
}

// EventLogger keeps an in-memory ring buffer of recent startup/runtime/error
// events while mirroring sanitized lines to terminal output and a local log file.
type EventLogger struct {
	mu       sync.Mutex
	nextID   int64
	maxItems int
	entries  []LogEntry
	console  io.Writer
	file     *os.File
	filePath string
}

// DefaultLogFilePath resolves a non-polluting OS cache/temp path for Web UI logs
// (never inside the user's game project repository).
func DefaultLogFilePath() string {
	if cacheDir, err := os.UserCacheDir(); err == nil && cacheDir != "" {
		return filepath.Join(cacheDir, "gameseal", "webui.log")
	}
	return filepath.Join(os.TempDir(), "gameseal-webui.log")
}

// NewEventLogger creates a logger writing to console and optionally logFilePath.
func NewEventLogger(console io.Writer, logFilePath string) *EventLogger {
	l := &EventLogger{
		maxItems: 250,
		entries:  make([]LogEntry, 0, 64),
		console:  console,
		filePath: logFilePath,
	}
	if logFilePath != "" {
		if err := os.MkdirAll(filepath.Dir(logFilePath), 0o750); err == nil {
			//nolint:gosec // G302/G304: user cache log path is strictly outside project repo.
			if f, ferr := os.OpenFile(logFilePath, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600); ferr == nil {
				l.file = f
			}
		}
	}
	return l
}

// Close flushes and closes the underlying log file if open.
func (l *EventLogger) Close() error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.file != nil {
		err := l.file.Close()
		l.file = nil
		return err
	}
	return nil
}

// FilePath returns the active persistent log file path (empty if disabled).
func (l *EventLogger) FilePath() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.file == nil {
		return ""
	}
	return l.filePath
}

// Log records a sanitized entry and mirrors it to terminal + log file.
func (l *EventLogger) Log(level, source, message, detail string) {
	if l == nil {
		return
	}
	msg := sanitizeLogText(message)
	det := sanitizeLogText(detail)
	now := time.Now().UTC().Format(time.RFC3339)

	l.mu.Lock()
	defer l.mu.Unlock()
	l.nextID++
	entry := LogEntry{
		ID:      l.nextID,
		Time:    now,
		Level:   level,
		Source:  source,
		Message: msg,
		Detail:  det,
	}
	if len(l.entries) >= l.maxItems {
		copy(l.entries, l.entries[1:])
		l.entries[len(l.entries)-1] = entry
	} else {
		l.entries = append(l.entries, entry)
	}

	line := fmt.Sprintf("[%s] [%s] [%s] %s", now, level, source, msg)
	if det != "" {
		line += " | " + det
	}
	line += "\n"

	if l.console != nil {
		_, _ = io.WriteString(l.console, line)
	}
	if l.file != nil {
		_, _ = io.WriteString(l.file, line)
	}
}

// Entries returns a snapshot copy of recorded log entries (newest last).
func (l *EventLogger) Entries() []LogEntry {
	if l == nil {
		return nil
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	out := make([]LogEntry, len(l.entries))
	copy(out, l.entries)
	return out
}

// Clear empties the in-memory ring buffer (persistent file history stays intact).
func (l *EventLogger) Clear() {
	if l == nil {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	l.entries = l.entries[:0]
}

func sanitizeLogText(s string) string {
	s = reRedactKey.ReplaceAllString(s, "[REDACTED_KEY]")
	s = reRedactToken.ReplaceAllString(s, "${1}[REDACTED]")
	return s
}
