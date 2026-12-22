package bootstrap

import (
	"bufio"
	"os"
	"path/filepath"
	"strings"
)

// LoadEnvFile 从当前目录逐级向上找 .env 并载入，已有的环境变量优先。
func LoadEnvFile() {
	directory, err := os.Getwd()
	if err != nil {
		return
	}
	for {
		file, err := os.Open(filepath.Join(directory, ".env"))
		if err == nil {
			defer file.Close()
			scanner := bufio.NewScanner(file)
			for scanner.Scan() {
				key, value, found := strings.Cut(strings.TrimSpace(scanner.Text()), "=")
				if !found || strings.HasPrefix(key, "#") {
					continue
				}
				if _, exists := os.LookupEnv(key); !exists {
					_ = os.Setenv(key, value)
				}
			}
			return
		}
		parent := filepath.Dir(directory)
		if parent == directory {
			return
		}
		directory = parent
	}
}
