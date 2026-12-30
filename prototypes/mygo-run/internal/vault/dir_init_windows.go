//go:build windows

package vault

import (
	"encoding/binary"
	"syscall"
	"unsafe"
)

const (
	winTokenIntegrityLevel = 25
	winSecurityMediumRID   = 0x2000
)

var (
	modAdvapi32      = syscall.NewLazyDLL("advapi32.dll")
	procGetTokenInfo = modAdvapi32.NewProc("GetTokenInformation")
)

type winTokenMandatoryLabel struct {
	Label struct {
		Sid        uintptr
		Attributes uint32
	}
}

// detectProcessLowIntegrity performs a read-only query of the current Windows process
// integrity level token. It returns true when running below Medium Mandatory Level
// (e.g., an executable built inside a Low Mandatory Level directory), which causes
// ERROR_ACCESS_DENIED when writing to Medium-integrity user/temp directories.
func detectProcessLowIntegrity() bool {
	var token syscall.Token
	proc, err := syscall.GetCurrentProcess()
	if err != nil {
		return false
	}
	if err := syscall.OpenProcessToken(proc, syscall.TOKEN_QUERY, &token); err != nil {
		return false
	}
	defer func() { _ = token.Close() }()

	var needed uint32
	r1, _, _ := procGetTokenInfo.Call(
		uintptr(token),
		winTokenIntegrityLevel,
		0,
		0,
		uintptr(unsafe.Pointer(&needed)),
	)
	if r1 != 0 || needed < uint32(unsafe.Sizeof(winTokenMandatoryLabel{})) || needed > 4096 {
		return false
	}
	buf := make([]byte, needed)
	base := uintptr(unsafe.Pointer(&buf[0]))
	r1, _, _ = procGetTokenInfo.Call(
		uintptr(token),
		winTokenIntegrityLevel,
		base,
		uintptr(len(buf)),
		uintptr(unsafe.Pointer(&needed)),
	)
	if r1 == 0 {
		return false
	}
	lbl := (*winTokenMandatoryLabel)(unsafe.Pointer(&buf[0]))
	// Compute SID offset strictly within buf (GetTokenInformation stores the SID inline).
	if lbl.Label.Sid < base {
		return false
	}
	off := int(lbl.Label.Sid - base)
	if off < 0 || off+8 > len(buf) {
		return false
	}
	sid := buf[off:]
	// Windows SID binary layout: Revision (1B), SubAuthorityCount (1B),
	// IdentifierAuthority (6B), SubAuthority[count] (4B little-endian each).
	// Mandatory Label authority is SECURITY_MANDATORY_LABEL_AUTHORITY ({0,0,0,0,0,16}).
	count := int(sid[1])
	if count == 0 || 8+4*count > len(sid) {
		return false
	}
	if sid[2] != 0 || sid[3] != 0 || sid[4] != 0 || sid[5] != 0 || sid[6] != 0 || sid[7] != 16 {
		return false
	}
	ridPos := 8 + 4*(count-1)
	rid := binary.LittleEndian.Uint32(sid[ridPos : ridPos+4])
	return rid < winSecurityMediumRID
}
