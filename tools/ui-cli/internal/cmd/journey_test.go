package cmd

import (
	"testing"

	"subnode-ui-cli/internal/journeys"
)

func TestSelectJourneys(t *testing.T) {
	all := []journeys.Journey{{Name: "a-login", Suite: "auth"}, {Name: "b-home", Suite: "core"}, {Name: "c-login", Suite: "core"}}
	for _, tt := range []struct {
		names  []string
		grep   string
		suites []string
		want   int // 0 means an error
	}{
		{nil, "", nil, 3},
		{[]string{"b-home"}, "", nil, 1},
		{[]string{"b-home", "nope"}, "", nil, 0},
		{nil, "LOGIN", nil, 2},
		{nil, "nope", nil, 0},
		{nil, "", []string{"auth", "core"}, 3},
		{nil, "", []string{"auth", "nope"}, 0},
		{nil, "home", []string{"auth"}, 0},
	} {
		got, err := selectJourneys(all, tt.names, tt.grep, tt.suites)
		if len(got) != tt.want || (err != nil) != (tt.want == 0) {
			t.Errorf("%+v: got %d journeys and error %v", tt, len(got), err)
		}
	}
}
