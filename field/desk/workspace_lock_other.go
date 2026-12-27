//go:build !darwin && !linux

package main

// Web storage has no file descriptor. Keep the optimistic version check
// and readback in persistCandidate and syncPersistLocked.
func withWorkspaceLock(apply func() error) error { return apply() }
