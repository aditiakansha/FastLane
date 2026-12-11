package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestParseDotEnv(t *testing.T) {
	in := `# comment
A=1
  B = two words
export C="quoted value"
D='single'
E="unterminated
F=postgres://u:p@h/db?x=1&y=2#frag
G=
=novalue
noequals
H="a"b"
`
	got := ParseDotEnv(in)
	want := map[string]string{
		"A": "1", "B": "two words", "C": "quoted value", "D": "single",
		"E": `"unterminated`, "F": "postgres://u:p@h/db?x=1&y=2#frag", "G": "", "H": `a"b`,
	}
	for k, v := range want {
		if g, ok := got[k]; !ok || g != v {
			t.Errorf("%s: got %q (present=%v) want %q", k, g, ok, v)
		}
	}
	if len(got) != len(want) {
		t.Errorf("extra keys: %v", got)
	}
}

func TestLoadEnvPrecedenceAndWalkUp(t *testing.T) {
	root := t.TempDir()
	sub := filepath.Join(root, "server", "cmd")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	write := func(name, body string) {
		if err := os.WriteFile(filepath.Join(root, name), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write(".env", "FL_T_A=from_env\nFL_T_B=from_env\nFL_T_PRESET=from_env\n")
	write(".env.local", "FL_T_A=from_local\n")
	t.Setenv("FL_T_PRESET", "real")
	for _, k := range []string{"FL_T_A", "FL_T_B"} {
		os.Unsetenv(k)
		t.Cleanup(func() { os.Unsetenv(k) })
	}

	loaded, err := LoadEnv(sub, 5)
	if err != nil || len(loaded) != 2 {
		t.Fatalf("loaded=%v err=%v", loaded, err)
	}
	if os.Getenv("FL_T_A") != "from_local" {
		t.Errorf(".env.local should win over .env, got %q", os.Getenv("FL_T_A"))
	}
	if os.Getenv("FL_T_B") != "from_env" {
		t.Errorf("B=%q", os.Getenv("FL_T_B"))
	}
	if os.Getenv("FL_T_PRESET") != "real" {
		t.Errorf("a real environment variable must not be overridden, got %q", os.Getenv("FL_T_PRESET"))
	}
	if l, _ := LoadEnv(t.TempDir(), 0); l != nil {
		t.Errorf("empty dir loaded %v", l)
	}
}

func TestRedactAndScrub(t *testing.T) {
	raw := "postgres://neondb_owner:s3cr3t-pw@ep-x-pooler.ap-southeast-1.aws.neon.tech/neondb?sslmode=require"
	r := RedactURL(raw)
	if strings.Contains(r, "s3cr3t-pw") || !strings.Contains(r, "ep-x-pooler") || !strings.Contains(r, "redacted") {
		t.Errorf("RedactURL = %q", r)
	}
	if RedactURL("not a url") != "<unparseable url>" {
		t.Error("unparseable url should be fully hidden")
	}
	msg := "dial failed for " + raw + " with password s3cr3t-pw"
	if s := Scrub(msg, raw); strings.Contains(s, "s3cr3t-pw") || strings.Contains(s, raw) {
		t.Errorf("Scrub leaked: %q", s)
	}
}

func TestIsPooledHost(t *testing.T) {
	if !IsPooledHost("postgres://u:p@ep-a-pooler.r.aws.neon.tech/db") {
		t.Error("pooled not detected")
	}
	if IsPooledHost("postgres://u:p@ep-a.r.aws.neon.tech/db") || IsPooledHost("%%%") {
		t.Error("false positive")
	}
}

func TestLoadEnvRelativeDirWalksUp(t *testing.T) {
	root := t.TempDir()
	sub := filepath.Join(root, "server")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, ".env"), []byte("FL_T_REL=yes\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	os.Unsetenv("FL_T_REL")
	t.Cleanup(func() { os.Unsetenv("FL_T_REL") })
	wd, _ := os.Getwd()
	if err := os.Chdir(sub); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chdir(wd) })
	loaded, err := LoadEnv(".", 3)
	if err != nil || len(loaded) != 1 || os.Getenv("FL_T_REL") != "yes" {
		t.Fatalf("loaded=%v err=%v val=%q", loaded, err, os.Getenv("FL_T_REL"))
	}
}
