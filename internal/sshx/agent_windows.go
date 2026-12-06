//go:build windows

package sshx

import (
	"context"
	"net"
	"os"
	"strings"
	"time"

	winio "github.com/Microsoft/go-winio"
)

// dialAgent connects to the Windows OpenSSH agent named pipe (or the pipe
// named by SSH_AUTH_SOCK).
func dialAgent(ctx context.Context) (net.Conn, error) {
	pipe := `\\.\pipe\openssh-ssh-agent`
	if v := os.Getenv("SSH_AUTH_SOCK"); strings.HasPrefix(v, `\\.\pipe\`) {
		pipe = v
	}
	cctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	return winio.DialPipeContext(cctx, pipe)
}
