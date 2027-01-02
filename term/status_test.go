package term

import (
	"encoding/base64"
	"strings"
	"testing"
)

func TestReportStatus(t *testing.T) {
	for _, c := range []struct {
		s    Status
		want string
	}{
		{Status{State: "clear"}, "state=clear"},
		{Status{ID: "1/build", State: "blocked", Kind: "auth", App: "brew", Title: "B", Msg: "a\x1b\nb"},
			"state=blocked:id=1/build:kind=auth:app=brew:title=Qg==:msg=YWI="},
		{Status{State: "done", App: "a:b;c\x1b"}, "state=done:app=abc"},
	} {
		var sb strings.Builder
		if err := ReportStatus(&sb, c.s); err != nil {
			t.Fatal(err)
		}
		if want := "\x1b]7501;" + c.want + "\x1b\\"; sb.String() != want {
			t.Errorf("%+v: got %q, want %q", c.s, sb.String(), want)
		}
	}
	// A long text ends at a whole character.
	got, _ := base64.StdEncoding.DecodeString(statusText("x"+strings.Repeat("é", 200), maxStatusTitle))
	if want := "x" + strings.Repeat("é", 95); string(got) != want {
		t.Errorf("got %d bytes, want %d", len(got), len(want))
	}
}
