package print

import (
	"fmt"
	"net"
	"time"
)

// SendTCP sends a raw job to a printer over TCP (usually port 9100).
func SendTCP(address string, payload []byte) error {
	address = normalizeAddress(address)
	conn, err := net.DialTimeout("tcp", address, 5*time.Second)
	if err != nil {
		return fmt.Errorf("connect %s: %w", address, err)
	}
	defer conn.Close()
	_ = conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
	if _, err := conn.Write(payload); err != nil {
		return fmt.Errorf("write %s: %w", address, err)
	}
	return nil
}
