// Copyright 2026 The GameSeal Authors
// SPDX-License-Identifier: Apache-2.0

package audit

import "context"

// Severity classifies audit findings into the three groups reported by CLI
// and Web UI (PRD §5.1 / §6).
type Severity string

const (
	SeverityHigh    Severity = "high"    // blocks release (exit code 10)
	SeverityWarning Severity = "warning" // advisory warning
	SeverityPass    Severity = "pass"    // check passed
)

// Finding is a single check outcome.
type Finding struct {
	RuleID      string   `json:"rule_id"`
	Severity    Severity `json:"severity"`
	Path        string   `json:"path,omitempty"`
	Message     string   `json:"message"`
	Remediation string   `json:"remediation,omitempty"`
}

// Report aggregates all findings for an audit run.
type Report struct {
	Target   string    `json:"target"`
	Engine   string    `json:"engine"`
	High     []Finding `json:"high"`
	Warnings []Finding `json:"warnings"`
	Passed   []Finding `json:"passed"`
}

// HasBlocking returns true when any high-severity leak was detected, which
// maps to exitcode.AuditBlocked (10).
func (r Report) HasBlocking() bool { return len(r.High) > 0 }

// Rule inspects a build target or project directory and emits findings.
type Rule interface {
	ID() string
	Run(ctx context.Context, target string) ([]Finding, error)
}
