package xhttp

import (
	"encoding/json"
	"fmt"
	"net/url"
	"strings"

	"github.com/l417325749/go-basic/xconf"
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
		return "[invalid URL]"
	}
	u.User = nil
	u.Fragment = ""
	q := u.Query()
	for key := range q {
		if sensitiveKey(key) {
			q.Set(key, "***")
		}
	}
	u.RawQuery = q.Encode()
	return truncateStr(u.String(), maxLogBody)
}

func sensitiveKey(key string) bool {
	key = strings.ToLower(key)
	if isSensitiveHeader(key) {
		return true
	}
	for _, part := range sensitiveQueryKeys {
		if strings.Contains(key, part) {
			return true
		}
	}
	return false
}

func logBodyEnabled(get func(string) any) bool {
	config, _ := get("http").(map[string]any)
	enabled, _ := config["log_body"].(bool)
	return enabled
}

func logBody(body []byte) string {
	if len(body) == 0 {
		return ""
	}
	if len(body) > 64*1024 {
		return "[body too large]"
	}
	var value any
	if err := json.Unmarshal(body, &value); err != nil {
		return "[non-JSON body omitted]"
	}
	switch value.(type) {
	case map[string]any, []any:
		redactJSON(value)
	default:
		return "[scalar body omitted]"
	}
	safe, _ := json.Marshal(value)
	return truncateStr(string(safe), maxLogBody)
}

func redactJSON(value any) {
	switch v := value.(type) {
	case map[string]any:
		for key, item := range v {
			if sensitiveKey(key) {
				v[key] = "***"
			} else {
				redactJSON(item)
			}
		}
	case []any:
		for _, item := range v {
			redactJSON(item)
		}
	}
}

func truncateStr(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "...(truncated)"
}

func logValue(value any) string {
	switch v := value.(type) {
	case nil:
		return ""
	case string:
		return logBody([]byte(v))
	case []byte:
		return logBody(v)
	default:
		raw, err := json.Marshal(v)
		if err != nil {
			return "[body omitted]"
		}
		return logBody(raw)
	}
}

func defaultLogBody() bool { return logBodyEnabled(xconf.Get) }

func errorType(err error) string { return fmt.Sprintf("%T", err) }
