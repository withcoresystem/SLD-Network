//go:build !windows

package print

import (
	"bytes"
	"fmt"
	"os/exec"
	"strings"
)

// On Linux, "spool:QueueName" uses CUPS via the lp command with raw input.
func spoolPrint(queue string, payload []byte) error {
	queue = strings.TrimSpace(queue)
	if queue == "" {
		return fmt.Errorf("CUPS queue name is required")
	}
	cmd := exec.Command("lp", "-d", queue, "-o", "raw")
	cmd.Stdin = bytes.NewReader(payload)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("lp -d %s: %w (%s)", queue, err, strings.TrimSpace(string(out)))
	}
	return nil
}

func spoolCheck(queue string) error {
	queue = strings.TrimSpace(queue)
	if queue == "" {
		return fmt.Errorf("CUPS queue name is required")
	}
	out, err := exec.Command("lpstat", "-p", queue).CombinedOutput()
	if err != nil {
		return fmt.Errorf("lpstat -p %s: %w (%s)", queue, err, strings.TrimSpace(string(out)))
	}
	return nil
}
