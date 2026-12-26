package exporter

import (
	"bytes"
	"cmp"
	"encoding/json"
	"fmt"
	"net/url"
	"regexp"
	"strings"
)

// kind is how to talk to an exporter. Its arguments are written here: the hub can only tell an
// address, a user and a database.
type kind struct {
	// up is the metric that tells whether the database has answered.
	up   string
	args []string
	// port means that the exporter cannot take a socket of the agent and has to listen itself. Then a
	// password of the agent closes the port from other programs.
	port bool
	// config makes the file with the passwords.
	config func([]Target) []byte
	// path is what to ask for, target is how the exporter calls the database in its log.
	path   func(Target) string
	target func(Target) string
}

// configFile is where an exporter finds its file: the agent leaves it open, and it is only in the memory.
const configFile = "/proc/self/fd/4"

func query(path string, kv ...string) string {
	v := url.Values{}
	for i := 0; i < len(kv); i += 2 {
		v.Set(kv[i], kv[i+1])
	}
	return path + "?" + v.Encode()
}

// section names the user of a database in the file. Two sources may read one database as two users.
func section(t Target) string {
	return fmt.Sprintf("s%x", hash(t.Addr, t.User, t.Password, t.Database, fmt.Sprint(t.TLS)))
}

// pgTarget names a database always: without a name the server looks for one called like the user.
func pgTarget(t Target) string {
	u := url.URL{Scheme: "postgresql", Host: t.Addr, Path: "/" + cmp.Or(t.Database, "postgres")}
	return u.String()
}

func redisURL(t Target) string {
	u := url.URL{Scheme: "redis", Host: t.Addr}
	if t.TLS {
		u.Scheme = "rediss"
	}
	if t.User != "" {
		u.User = url.User(t.User)
	}
	return u.String()
}

var kinds = map[string]kind{
	Postgres: {
		up: "pg_up",
		args: []string{
			"--config.file=" + configFile, "--web.systemd-socket", "--log.level=warn", "--log.format=json",
			// Dozens of series for every table and role: a database with thousands of tables would not fit into the limits of a source.
			"--no-collector.stat_user_tables", "--no-collector.statio_user_tables", "--no-collector.roles",
		},
		config: func(list []Target) []byte {
			mode := map[bool]string{false: "disable", true: "require"}
			modules := map[string]any{}
			for _, t := range list {
				modules[section(t)] = map[string]any{
					"type": "userpass", "userpass": map[string]string{"username": t.User, "password": t.Password},
					"options": map[string]string{"sslmode": mode[t.TLS], "connect_timeout": "5"},
				}
			}
			raw, _ := json.Marshal(map[string]any{"auth_modules": modules}) // JSON is YAML too
			return raw
		},
		path:   func(t Target) string { return query("/probe", "target", pgTarget(t), "auth_module", section(t)) },
		target: pgTarget,
	},
	MySQL: {
		up:   "mysql_up",
		args: []string{"--config.my-cnf=" + configFile, "--web.systemd-socket", "--log.level=error", "--log.format=json"},
		config: func(list []Target) []byte {
			var b bytes.Buffer
			for _, t := range list {
				fmt.Fprintf(&b, "[%s]\nuser=%s\npassword=%s\n", section(t), iniText(t.User), iniText(t.Password))
				if t.TLS {
					b.WriteString("tls=skip-verify\n")
				}
			}
			return b.Bytes()
		},
		path:   func(t Target) string { return query("/probe", "target", t.Addr, "auth_module", section(t)) },
		target: func(t Target) string { return t.Addr },
	},
	Redis: {
		up: "redis_up", port: true,
		args: []string{
			"--redis.addr=", "--redis.password-file=" + configFile, "--redis-only-metrics", "--set-client-name=false", "--skip-tls-verification",
			"--connection-timeout=5s", "--log-level=ERROR", "--log-format=json",
		},
		config: func(list []Target) []byte {
			passwords := map[string]string{}
			for _, t := range list {
				passwords[redisURL(t)] = t.Password
			}
			raw, _ := json.Marshal(passwords)
			return raw
		},
		path:   func(t Target) string { return query("/scrape", "target", redisURL(t)) },
		target: redisURL,
	},
}

// iniText writes a value so that the reader of mysqld_exporter gets it back: it takes away quotes and
// puts the environment in place of a dollar.
func iniText(s string) string {
	s = strings.ReplaceAll(s, "$", "$$")
	if strings.Contains(s, "`") {
		return `"""` + s + `"""`
	}
	return "`" + s + "`"
}

// up looks for the metric that tells whether the database has answered.
func up(raw []byte, name string) bool {
	return bytes.HasPrefix(raw, []byte(name+" 1\n")) || bytes.Contains(raw, []byte("\n"+name+" 1\n"))
}

var redisSaid = regexp.MustCompile(`redis_exporter_last_scrape_error\{err="((?:[^"\\]|\\.)*)"\}`)

// said finds the words of Redis: they are in a label.
func said(raw []byte) string {
	if m := redisSaid.FindSubmatch(raw); m != nil {
		return string(m[1])
	}
	return ""
}

// reasons are the words of databases. Their codes do not depend on the language.
var reasons = []struct {
	words *regexp.Regexp
	err   error
}{
	{regexp.MustCompile(`\(28P01\)|Error 1045\b|Error 1698\b|WRONGPASS|NOAUTH|invalid password|invalid username`), ErrPassword},
	{regexp.MustCompile(`\(42501\)|Error (1044|1142|1227)\b|NOPERM`), ErrGrant},
	{regexp.MustCompile(`\(28000\)|Error (1129|1130)\b|protected mode`), ErrDenied},
	{regexp.MustCompile(`\(3D000\)|Error 1049\b`), ErrDatabase},
	{regexp.MustCompile(`\(53300\)|Error (1040|1203|1226)\b|max number of clients`), ErrFull},
	{regexp.MustCompile(`(?i)\btls\b|\bssl\b|x509|handshake`), ErrTLS},
	{regexp.MustCompile(`(?i)timeout|deadline`), ErrTimeout},
	{regexp.MustCompile(`(?i)connection refused`), ErrRefused},
}

func reason(words string) error {
	for _, r := range reasons {
		if r.words.MatchString(words) {
			return r.err
		}
	}
	return ErrFailed
}
