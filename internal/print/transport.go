package print

import (
	"fmt"
	"net"
	"os"
	"strings"
	"time"
)

// Send writes a raw job using the transport encoded in the address:
//   - host:port            raw TCP (port 9100)
//   - tcp://host:port      raw TCP
//   - spool:Queue Name     Windows print spooler (RAW datatype)
//   - usb:/dev/usb/lp0     Linux USB printer device
//   - file:/path/job.bin   write to a file (testing/debug)
func Send(address string, payload []byte) error {
	address = strings.TrimSpace(address)
	if address == "" {
		return fmt.Errorf("printer address is required")
	}
	switch {
	case strings.HasPrefix(address, "spool:"):
		return spoolPrint(strings.TrimSpace(strings.TrimPrefix(address, "spool:")), payload)
	case strings.HasPrefix(address, "usb:"):
		return writeDevice(strings.TrimSpace(strings.TrimPrefix(address, "usb:")), payload)
	case strings.HasPrefix(address, "file:"):
		return os.WriteFile(strings.TrimSpace(strings.TrimPrefix(address, "file:")), payload, 0o644)
	case strings.HasPrefix(address, "/dev/"):
		return writeDevice(address, payload)
	default:
		return SendTCP(strings.TrimPrefix(address, "tcp://"), payload)
	}
}

// CheckAddress validates a printer address without printing.
func CheckAddress(address string) error {
	address = strings.TrimSpace(address)
	if address == "" {
		return fmt.Errorf("address is required")
	}
	switch {
	case strings.HasPrefix(address, "spool:"):
		return spoolCheck(strings.TrimSpace(strings.TrimPrefix(address, "spool:")))
	case strings.HasPrefix(address, "usb:"):
		path := strings.TrimSpace(strings.TrimPrefix(address, "usb:"))
		file, err := os.OpenFile(path, os.O_WRONLY, 0)
		if err != nil {
			return err
		}
		return file.Close()
	case strings.HasPrefix(address, "file:"):
		path := strings.TrimSpace(strings.TrimPrefix(address, "file:"))
		if path == "" {
			return fmt.Errorf("file path is required")
		}
		file, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY, 0o644)
		if err != nil {
			return err
		}
		return file.Close()
	case strings.HasPrefix(address, "/dev/"):
		file, err := os.OpenFile(address, os.O_WRONLY, 0)
		if err != nil {
			return err
		}
		return file.Close()
	default:
		address = strings.TrimPrefix(address, "tcp://")
		if _, _, err := net.SplitHostPort(address); err != nil {
			address += ":9100"
		}
		conn, err := net.DialTimeout("tcp", address, 3*time.Second)
		if err != nil {
			return err
		}
		return conn.Close()
	}
}

func writeDevice(path string, payload []byte) error {
	if path == "" {
		return fmt.Errorf("device path is required")
	}
	file, err := os.OpenFile(path, os.O_WRONLY, 0)
	if err != nil {
		return err
	}
	defer file.Close()
	_, err = file.Write(payload)
	return err
}
