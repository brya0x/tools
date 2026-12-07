//go:build !darwin || !cgo

// Package keychain stores connector secrets in the macOS login keychain; on other systems it only fails.
package keychain

import "errors"

// ErrNotFound means no item has that service and account.
var ErrNotFound = errors.New("keychain: item not found")

var errUnsupported = errors.New("keychain: needs macOS and cgo")

func Set(service, account string, value []byte, exe string) error { return errUnsupported }
func Get(service, account string) ([]byte, error)                 { return nil, errUnsupported }
func Exists(service, account string) bool                         { return false }
func Delete(service, account string) error                        { return errUnsupported }
