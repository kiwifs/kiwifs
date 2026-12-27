package importer

import (
	"net/url"
	"regexp"
	"strings"
)

// RedactedSecret replaces passwords in DSNs returned by the API. Posting a
// DSN that still contains it back means "keep the stored password".
const RedactedSecret = "xxxxx"

var (
	kvPasswordRe    = regexp.MustCompile(`(?i)\b(password|pwd)\s*=\s*('[^']*'|"[^"]*"|[^\s;]*)`)
	mysqlUserinfoRe = regexp.MustCompile(`^([^:@/\s]*):([^@]*)@`)
)

// RedactDSN hides the password in a connection string: URL userinfo
// (postgres://u:p@h, mongodb://...), MySQL "user:pass@tcp(...)" and
// key=value "password=..." forms.
func RedactDSN(dsn string) string {
	if dsn == "" {
		return dsn
	}
	if strings.Contains(dsn, "://") {
		if u, err := url.Parse(dsn); err == nil && u.User != nil {
			if _, has := u.User.Password(); has {
				u.User = url.UserPassword(u.User.Username(), RedactedSecret)
			}
			q := u.Query()
			changed := false
			for k := range q {
				if strings.EqualFold(k, "password") || strings.EqualFold(k, "pwd") {
					q.Set(k, RedactedSecret)
					changed = true
				}
			}
			if changed {
				u.RawQuery = q.Encode()
			}
			return u.String()
		}
	}
	dsn = kvPasswordRe.ReplaceAllString(dsn, "${1}="+RedactedSecret)
	if m := mysqlUserinfoRe.FindStringSubmatch(dsn); m != nil && m[2] != "" {
		dsn = m[1] + ":" + RedactedSecret + "@" + dsn[len(m[0]):]
	}
	return dsn
}

// Redacted returns a copy of c that is safe to send to API clients.
func (c *ConnectionMeta) Redacted() *ConnectionMeta {
	out := *c
	out.DSN = RedactDSN(c.DSN)
	out.URI = RedactDSN(c.URI)
	return &out
}

// RestoreRedacted keeps a stored DSN when the client sends back the
// redacted form of it.
func RestoreRedacted(posted, stored string) string {
	if posted != "" && stored != "" && strings.Contains(posted, RedactedSecret) && posted == RedactDSN(stored) {
		return stored
	}
	return posted
}
