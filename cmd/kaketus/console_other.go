//go:build !windows

package main

import "errors"

// ownsConsole is only meaningful on Windows, where a double-clicked program
// gets a console window that closes when it exits.
func ownsConsole() bool { return false }

func openBrowser(string) error { return errors.New("not supported on this platform") }
