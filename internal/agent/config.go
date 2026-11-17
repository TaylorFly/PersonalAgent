package agent

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"log"
	"os"
	"strings"
)

type Credential struct {
	BaseUrl string
	ApiKey  string
	Model   string
}

var EnvError = errors.New("请检查当前工作目录下的 .env 或环境变量")

func NewCredential() (*Credential, error) {
	for _, name := range []string{"OPENAI_MODEL", "OPENAI_BASE_URL", "OPENAI_API_KEY"} {
		if strings.TrimSpace(os.Getenv(name)) == "" {
			log.Printf("缺少配置 %s；请检查当前工作目录下的 .env 或环境变量", name)
			return nil, EnvError
		}
	}
	model := strings.TrimSpace(os.Getenv("OPENAI_MODEL"))
	baseUrl := strings.TrimSpace(os.Getenv("OPENAI_BASE_URL"))
	apiKey := strings.TrimSpace(os.Getenv("OPENAI_API_KEY"))
	return &Credential{BaseUrl: baseUrl, ApiKey: apiKey, Model: model}, nil
}

// newSessionID 给网关用的进程级随机 id。
func newSessionID() string {
	var b [8]byte
	_, _ = rand.Read(b[:])
	return hex.EncodeToString(b[:])
}
