package main

import (
	"testing"

	"barista/internal/cli"
)

func TestJSONUsage(t *testing.T) {
	for _, tc := range []struct {
		args []string
		want string
		json bool
	}{
		{[]string{"git", "checkout", "--json"}, "git checkout", true},
		{[]string{"--json", "git", "status", "--badflag"}, "git status", true},
		{[]string{"git", "status", "--badflag", "--json"}, "git status", true},
		{[]string{"git", "status", "--repo", "--json"}, "git status", false},
		{[]string{"git", "status", "--json", "--json=false"}, "git status", false},
		{[]string{"java", "--", "--json"}, "java", false},
		{[]string{"schema", "show", "--json"}, "schema show", false},
		{[]string{"help", "--json"}, "help", false},
	} {
		name, ok := jsonUsage(cli.NewRootCmd("test"), tc.args)
		if name != tc.want || ok != tc.json {
			t.Errorf("%v: got %q,%v", tc.args, name, ok)
		}
	}
}
