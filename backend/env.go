package main

import (
	"bufio"
	"fmt"
	"os"
	"strings"
)

// Load local configuration without overriding an exported environment value.
// Only plain KEY=value and optionally quoted values are supported; no expansion.
func loadLocalEnv(path string) error {
	file, err := os.Open(path)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	defer file.Close()
	scanner := bufio.NewScanner(file)
	line := 0
	for scanner.Scan() {
		line++
		value := strings.TrimSpace(scanner.Text())
		if value == "" || strings.HasPrefix(value, "#") {
			continue
		}
		key, raw, ok := strings.Cut(strings.TrimPrefix(value, "export "), "=")
		key = strings.TrimSpace(key)
		raw = strings.TrimSpace(raw)
		if !ok || key == "" || strings.ContainsAny(key, " \t\r\n") {
			return fmt.Errorf("configuração inválida em %s, linha %d", path, line)
		}
		if len(raw) >= 2 && (raw[0] == '\'' && raw[len(raw)-1] == '\'' || raw[0] == '"' && raw[len(raw)-1] == '"') {
			raw = raw[1 : len(raw)-1]
		}
		if _, exists := os.LookupEnv(key); !exists {
			if err := os.Setenv(key, raw); err != nil {
				return fmt.Errorf("variável inválida na linha %d", line)
			}
		}
	}
	return scanner.Err()
}
