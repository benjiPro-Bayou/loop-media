package admin

import (
	"testing"
	"time"
)

func TestLogQL(t *testing.T) {
	for _, c := range []struct {
		q    LogQuery
		want string
		bad  bool
	}{
		{q: LogQuery{}, want: `{service=~".+"}`},
		{q: LogQuery{Services: []string{"gateway"}, TraceID: "req_123456"}, want: `{service=~"gateway"} |= "req_123456"`},
		{q: LogQuery{Contains: "a\"b`c", Excludes: "\\"}, want: `{service=~".+"} |= "a\"b` + "`" + `c" != "\\"`},
		{q: LogQuery{Level: "warn"}, want: `{service=~".+"} | json lvl="level" | lvl=~"(?i)warn.*"`},
		{q: LogQuery{Services: []string{`a"}`}}, bad: true},
		{q: LogQuery{Level: "trace"}, bad: true},
		{q: LogQuery{TraceID: "x y"}, bad: true},
		{q: LogQuery{Contains: "a\nb"}, bad: true},
	} {
		got, err := LogQL(c.q)
		if c.bad != (err != nil) || (!c.bad && got != c.want) {
			t.Errorf("LogQL(%+v) = %q, %v; want %q", c.q, got, err, c.want)
		}
	}
}

func TestParseLine(t *testing.T) {
	at := time.Unix(0, 0)
	l := parseLine(at, "core-api", `{"level":"WARN","msg":"slow","request_id":"req_1"}`)
	if l.Level != "warn" || l.Message != "slow" || l.TraceID != "req_1" {
		t.Errorf("json = %+v", l)
	}
	if l := parseLine(at, "keycloak", "2026 ERROR boom"); l.Level != "error" || l.Message != "2026 ERROR boom" {
		t.Errorf("text = %+v", l)
	}
}
