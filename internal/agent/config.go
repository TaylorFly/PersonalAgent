package agent

import (
	"crypto/rand"
	"encoding/hex"
)

type Credential struct {
	BaseUrl string
	ApiKey  string
	Model   string
}

// newSessionID 给网关用的进程级随机 id。
func newSessionID() string {
	var b [8]byte
	_, _ = rand.Read(b[:])
	return hex.EncodeToString(b[:])
}
