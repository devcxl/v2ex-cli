package v2ex

import (
	"bufio"
	"errors"
	"os"
	"path/filepath"
	"strings"
)

// ErrNoToken is returned when V2EX_TOKEN cannot be found in the process
// environment or in the .env file.
var ErrNoToken = errors.New("V2EX_TOKEN is not configured")

// ResolveToken returns V2EX_TOKEN from the process environment, falling back
// to the .env file in dir. The token is never included in error messages.
func ResolveToken(getenv func(string) string, dir string) (string, error) {
	if getenv != nil {
		if token := strings.TrimSpace(getenv("V2EX_TOKEN")); token != "" {
			return token, nil
		}
	}
	if dir != "" {
		if token, ok := dotEnvValue(filepath.Join(dir, ".env"), "V2EX_TOKEN"); ok {
			if token = strings.TrimSpace(token); token != "" {
				return token, nil
			}
		}
	}
	return "", ErrNoToken
}

func dotEnvValue(path, wantKey string) (string, bool) {
	f, err := os.Open(path)
	if err != nil {
		return "", false
	}
	defer f.Close()

	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	first := true
	for scanner.Scan() {
		line := scanner.Text()
		if first {
			line = strings.TrimPrefix(line, "\ufeff")
			first = false
		}
		key, value, ok := parseDotEnvLine(line)
		if ok && key == wantKey {
			return value, true
		}
	}
	return "", false
}

func parseDotEnvLine(line string) (key, value string, ok bool) {
	line = strings.TrimSpace(line)
	if line == "" || strings.HasPrefix(line, "#") {
		return "", "", false
	}
	if strings.HasPrefix(line, "export") && len(line) > len("export") && (line[len("export")] == ' ' || line[len("export")] == '\t') {
		line = strings.TrimSpace(line[len("export"):])
	}
	rawKey, rawValue, found := strings.Cut(line, "=")
	if !found {
		return "", "", false
	}
	key = strings.TrimSpace(rawKey)
	if key == "" || strings.ContainsAny(key, " \t") {
		return "", "", false
	}
	value, ok = parseDotEnvValue(rawValue)
	return key, value, ok
}

func parseDotEnvValue(raw string) (string, bool) {
	leftTrimmed := strings.TrimLeft(raw, " \t")
	if leftTrimmed == "" {
		return "", true
	}
	switch leftTrimmed[0] {
	case '\'':
		end := strings.IndexByte(leftTrimmed[1:], '\'')
		if end < 0 {
			return "", false
		}
		return leftTrimmed[1 : 1+end], true
	case '"':
		var b strings.Builder
		for i := 1; i < len(leftTrimmed); i++ {
			ch := leftTrimmed[i]
			if ch == '"' {
				return b.String(), true
			}
			if ch == '\\' && i+1 < len(leftTrimmed) {
				i++
				switch leftTrimmed[i] {
				case 'n':
					b.WriteByte('\n')
				case 'r':
					b.WriteByte('\r')
				case 't':
					b.WriteByte('\t')
				case '"', '\\':
					b.WriteByte(leftTrimmed[i])
				default:
					b.WriteByte('\\')
					b.WriteByte(leftTrimmed[i])
				}
				continue
			}
			b.WriteByte(ch)
		}
		return "", false
	default:
		// An unquoted value ends at an inline comment introduced by whitespace
		// (or by "#" at the very start). Scanning the untrimmed value keeps the
		// distinction between "  # comment" and a literal value like "abc#def".
		value := raw
		for i := 0; i < len(raw); i++ {
			if raw[i] == '#' && (i == 0 || raw[i-1] == ' ' || raw[i-1] == '\t') {
				value = raw[:i]
				break
			}
		}
		return strings.TrimSpace(value), true
	}
}
