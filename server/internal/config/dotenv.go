// Package config loads settings for the server: a tiny .env reader and helpers
// for handling secrets safely. Standard library only.
package config

import (
	"bufio"
	"net/url"
	"os"
	"path/filepath"
	"strings"
)

// ParseDotEnv parses KEY=VALUE lines. It ignores blank lines and lines that
// start with #, accepts an optional "export " prefix, and strips one pair of
// matching surrounding quotes from the value. It does not expand variables and
// does not treat # inside a value as a comment (URLs can contain it).
func ParseDotEnv(content string) map[string]string {
	out := map[string]string{}
	sc := bufio.NewScanner(strings.NewReader(content))
	sc.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		line = strings.TrimSpace(strings.TrimPrefix(line, "export "))
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		k = strings.TrimSpace(k)
		if k == "" {
			continue
		}
		v = strings.TrimSpace(v)
		if len(v) >= 2 && (v[0] == '"' || v[0] == '\'') && v[len(v)-1] == v[0] {
			v = v[1 : len(v)-1]
		}
		out[k] = v
	}
	return out
}

// LoadEnv looks for .env.local and .env in dir and then in up to maxUp parent
// directories, stopping at the first directory that has either. Values are set
// in the process environment only if the variable is not already set, so a real
// environment variable always wins. Within a directory, .env.local is read
// first and therefore wins over .env. It returns the files it loaded.
func LoadEnv(dir string, maxUp int) ([]string, error) {
	// Relative paths such as "." have no parent to walk up to, so resolve first.
	abs, err := filepath.Abs(dir)
	if err != nil {
		return nil, err
	}
	dir = abs
	for i := 0; i <= maxUp; i++ {
		var loaded []string
		for _, name := range []string{".env.local", ".env"} {
			p := filepath.Join(dir, name)
			b, err := os.ReadFile(p)
			if err != nil {
				if os.IsNotExist(err) {
					continue
				}
				return loaded, err
			}
			for k, v := range ParseDotEnv(string(b)) {
				if _, set := os.LookupEnv(k); !set {
					if err := os.Setenv(k, v); err != nil {
						return loaded, err
					}
				}
			}
			loaded = append(loaded, p)
		}
		if len(loaded) > 0 {
			return loaded, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
		dir = parent
	}
	return nil, nil
}

// RedactURL hides the password in a connection URL so it is safe to log.
// Anything that does not parse as a URL is replaced entirely.
func RedactURL(raw string) string {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return "<unparseable url>"
	}
	if u.User != nil {
		if _, has := u.User.Password(); has {
			u.User = url.UserPassword(u.User.Username(), "redacted")
		}
	}
	return u.String()
}

// Scrub removes every occurrence of each secret from s. Use it on error
// messages from drivers before printing them.
func Scrub(s string, secrets ...string) string {
	for _, sec := range secrets {
		if sec != "" {
			s = strings.ReplaceAll(s, sec, "<redacted>")
		}
		if u, err := url.Parse(sec); err == nil && u.User != nil {
			if pw, ok := u.User.Password(); ok && pw != "" {
				s = strings.ReplaceAll(s, pw, "<redacted>")
			}
		}
	}
	return s
}

// IsPooledHost reports whether a Neon connection URL points at the pooled
// (PgBouncer) endpoint, whose hostname contains "-pooler".
func IsPooledHost(raw string) bool {
	u, err := url.Parse(raw)
	return err == nil && strings.Contains(u.Hostname(), "-pooler")
}
