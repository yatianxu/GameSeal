// Copyright 2026 The GameSeal Authors
// SPDX-License-Identifier: Apache-2.0

// Package exitcode defines the stable, layered process exit code contract
// (see docs/cli-contract.md). These values are part of the public API:
// never renumber an existing code.
package exitcode

import "errors"

// Code is a process exit code.
type Code int

const (
	OK             Code = 0  // 成功
	Runtime        Code = 1  // 运行时错误
	Usage          Code = 2  // 参数 / 配置错误
	Key            Code = 3  // 私钥异常
	StagingLocked  Code = 4  // Staging 锁冲突
	AuditBlocked   Code = 10 // 审计发现高危泄漏阻断
	ForensicsNoHit Code = 20 // 取证未命中
)

// Error carries an exit code alongside an error.
type Error struct {
	Code Code
	Err  error
}

func (e *Error) Error() string { return e.Err.Error() }
func (e *Error) Unwrap() error { return e.Err }

// New wraps err with code.
func New(code Code, err error) error {
	if err == nil {
		return nil
	}
	return &Error{Code: code, Err: err}
}

// Of extracts the exit code from err (OK for nil, Runtime for unknown errors).
func Of(err error) Code {
	if err == nil {
		return OK
	}
	var e *Error
	if errors.As(err, &e) {
		return e.Code
	}
	return Runtime
}
