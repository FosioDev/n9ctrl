package core

import (
	"bytes"
	"net"
	"os"
	"path/filepath"
	"time"
)

// These two unsolicited reports were captured on the N9 Hybrid USB dongle.
// Ordinary noise mode replies share the command ID but have different payloads.
func wearEvent(target byte, frame []byte) string {
	if target != TargetHeadset || len(frame) != 12 ||
		!bytes.Equal(frame[:9], []byte{5, 0x5d, 8, 0, 1, 9, 5, 0, 0}) {
		return ""
	}
	switch [3]byte(frame[9:12]) {
	case [3]byte{0, 0xcc, 0x34}:
		return "off-head"
	case [3]byte{0, 0xf8, 0xec}:
		return "on-head"
	}
	return ""
}

func notifyWear(event string) {
	dir := os.Getenv("XDG_RUNTIME_DIR")
	if dir == "" {
		return
	}
	destination := &net.UnixAddr{Name: filepath.Join(dir, "n9ctrl-wear.sock"), Net: "unixgram"}
	conn, err := net.DialUnix("unixgram", nil, destination)
	if err != nil {
		return
	}
	defer conn.Close()
	conn.SetWriteDeadline(time.Now().Add(50 * time.Millisecond))
	conn.Write([]byte(event))
}
