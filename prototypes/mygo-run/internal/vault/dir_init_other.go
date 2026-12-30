//go:build !windows

package vault

// detectProcessLowIntegrity is a no-op outside Windows.
func detectProcessLowIntegrity() bool {
	return false
}
