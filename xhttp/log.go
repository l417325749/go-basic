package xhttp

import (
	"fmt"
	"net/http"
	"net/url"
	"strings"
)

const maxLogBody = 2048

var sensitiveHeaders = map[string]struct{}{
	"authorization":       {},
	"proxy-authorization": {},
	"cookie":              {},
	"set-cookie":          {},
	"x-api-key":           {},
	"x-auth-token":        {},
	"sign":                {},
}

var sensitiveQueryKeys = []string{"access_token", "token", "sign", "secret", "password", "app_secret"}

func isSensitiveHeader(key string) bool {
	_, ok := sensitiveHeaders[strings.ToLower(key)]
	return ok
}

func redactURL(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return truncateStr(raw, maxLogBody)
	}
	q := u.Query()
	changed := false
	for _, key := range sensitiveQueryKeys {
		if q.Has(key) {
			q.Set(key, "***")
			changed = true
		}
	}
	if changed {
		u.RawQuery = q.Encode()
	}
	return u.String()
}

func redactHTTPHeader(h http.Header) http.Header {
	if h == nil {
		return nil
	}
	out := h.Clone()
	for key := range out {
		if isSensitiveHeader(key) {
			out.Set(key, "***")
		}
	}
	return out
}

func truncateBytes(b []byte) string {
	return truncateStr(string(b), maxLogBody)
}

func truncateStr(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "...(truncated)"
}

func logValue(v any) any {
	switch t := v.(type) {
	case string:
		return truncateStr(t, maxLogBody)
	case []byte:
		return truncateStr(string(t), maxLogBody)
	default:
		return truncateStr(fmt.Sprint(v), maxLogBody)
	}
}
