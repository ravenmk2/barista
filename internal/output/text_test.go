package output

import (
	"bytes"
	"maps"
	"strings"
	"testing"
)

func TestBranchClass(t *testing.T) {
	cases := map[string]branchClassT{
		"main":             classTrunk,
		"master":           classTrunk,
		"trunk":            classTrunk,
		"develop":          classDev,
		"dev":              classDev,
		"feature/login":    classFeature,
		"release/1.2":      classRelease,
		"hotfix/urgent":    classFix,
		"fix/typo":         classFix,
		"bugfix/crash":     classFix,
		"origin/main":      classTrunk,
		"origin/feature/x": classFeature,
		"custom/x":         classOther,
		"feature":          classOther,
		"features/x":       classOther,
		"fix":              classOther,
		"maintenance":      classOther,
		"":                 classOther,
	}
	for branch, want := range cases {
		if got := branchClass(branch); got != want {
			t.Errorf("branchClass(%q) = %d, want %d", branch, got, want)
		}
	}
}

func TestBranchPaletteDisabled(t *testing.T) {
	p := NewPalette(false)
	for _, b := range []string{"main", "develop", "feature/x", "release/1.0", "hotfix/y", "custom/z"} {
		if got := p.Branch(b); got != b {
			t.Errorf("disabled palette Branch(%q) = %q, want unchanged", b, got)
		}
	}
}

func TestBranchPaletteEnabled(t *testing.T) {
	p := newPalette(true, true, "truecolor")
	if got := p.Branch("main"); got != "\x1b[38;2;18;199;143mmain\x1b[0m" {
		t.Errorf("trunk branch should be green, got %q", got)
	}
	if got := p.Branch("custom/x"); got != "custom/x" {
		t.Errorf("unclassified branch should stay uncolored, got %q", got)
	}
}

func TestNameWidth(t *testing.T) {
	if got := NameWidth(nil); got != 1 {
		t.Errorf("empty names: got %d, want 1", got)
	}
	if got := NameWidth([]string{"a", "order-service", "api"}); got != len("order-service") {
		t.Errorf("got %d, want %d", got, len("order-service"))
	}
	long := make([]byte, 100)
	for i := range long {
		long[i] = 'x'
	}
	if got := NameWidth([]string{string(long)}); got != maxNameWidth {
		t.Errorf("overlong name: got %d, want cap %d", got, maxNameWidth)
	}
}

func TestPadName(t *testing.T) {
	if got := padName("api", 5); got != "api  " {
		t.Errorf("pad: got %q", got)
	}
	long := "order-service-with-a-very-long-name"
	if got := padName(long, 10); got != "order-ser…" {
		t.Errorf("truncate: got %q", got)
	}
	if got := padName("服务abc", 5); len([]rune(got)) != 5 {
		t.Errorf("multibyte pad: got %q (runes %d)", got, len([]rune(got)))
	}
}
func TestStatusDetailTrackedMarker(t *testing.T) {
	p := NewPalette(false)
	base := map[string]any{"ahead": 1, "behind": 2, "staged": 0, "modified": 3, "untracked": 0}

	tracked := Result{Branch: "main", Detail: map[string]any{"tracked": true}}
	maps.Copy(tracked.Detail, base)
	if got, want := statusDetail(p, tracked), "main ahead=1 behind=2 staged=0 modified=3 untracked=0"; got != want {
		t.Errorf("tracked: got %q, want %q", got, want)
	}

	local := Result{Branch: "feature/x", Detail: map[string]any{"tracked": false}}
	maps.Copy(local.Detail, base)
	if got, want := statusDetail(p, local), "feature/x* ahead=- behind=- staged=0 modified=3 untracked=0"; got != want {
		t.Errorf("untracked: got %q, want %q", got, want)
	}
}

func ptrInt(n int) *int { return &n }

func TestFetchDetail(t *testing.T) {
	p := NewPalette(false)

	upToDate := Result{Branch: "main", Detail: map[string]any{"prune": false, "updated": false, "updates": []RefUpdate{}}}
	if got, want := fetchDetail(p, upToDate), "main up to date"; got != want {
		t.Errorf("up to date: got %q, want %q", got, want)
	}

	advanced := Result{Branch: "main", Detail: map[string]any{
		"prune": false, "updated": true,
		"updates": []RefUpdate{
			{Ref: "origin/main", Kind: RefUpdated, Old: "a", New: "b", Commits: ptrInt(5)},
			{Ref: "origin/dev", Kind: RefUpdated, Old: "c", New: "d", Commits: ptrInt(1)},
		},
	}}
	if got, want := fetchDetail(p, advanced), "main fetched, 2 refs advanced (+6 commits)"; got != want {
		t.Errorf("advanced: got %q, want %q", got, want)
	}

	mixed := Result{Branch: "main", Detail: map[string]any{
		"prune": true, "updated": true,
		"updates": []RefUpdate{
			{Ref: "origin/main", Kind: RefUpdated, Old: "a", New: "b", Commits: ptrInt(1)},
			{Ref: "origin/feature", Kind: RefNew, New: "c"},
			{Ref: "origin/stale", Kind: RefDeleted, Old: "d"},
		},
	}}
	if got, want := fetchDetail(p, mixed), "main fetched, 1 ref advanced (+1 commit), 1 new ref, 1 pruned ref"; got != want {
		t.Errorf("mixed: got %q, want %q", got, want)
	}
}

func TestPullDetail(t *testing.T) {
	p := NewPalette(false)

	upToDate := Result{Branch: "main", Detail: map[string]any{"rebase": false, "updated": false, "commits": 0, "commitList": []string{}}}
	if got, want := pullDetail(p, upToDate), "main up to date"; got != want {
		t.Errorf("up to date: got %q, want %q", got, want)
	}

	one := Result{Branch: "main", Detail: map[string]any{"rebase": false, "updated": true, "commits": 1, "commitList": []string{"a1b2c3d fix"}}}
	if got, want := pullDetail(p, one), "main pulled, 1 new commit"; got != want {
		t.Errorf("one commit: got %q, want %q", got, want)
	}

	many := Result{Branch: "main", Detail: map[string]any{"rebase": true, "updated": true, "commits": 3, "commitList": []string{"a", "b", "c"}}}
	if got, want := pullDetail(p, many), "main pulled, 3 new commits"; got != want {
		t.Errorf("many commits: got %q, want %q", got, want)
	}
}

func TestFetchPullAttemptsSuffix(t *testing.T) {
	p := NewPalette(false)

	upToDate := Result{Branch: "main", Detail: map[string]any{"updated": false, "updates": []RefUpdate{}, "attempts": 3}}
	if got, want := fetchDetail(p, upToDate), "main up to date (3 attempts)"; got != want {
		t.Errorf("fetch with retries: got %q, want %q", got, want)
	}
	upToDate.Detail["attempts"] = 1
	if got, want := fetchDetail(p, upToDate), "main up to date"; got != want {
		t.Errorf("fetch first try: got %q, want %q", got, want)
	}
	pulled := Result{Branch: "main", Detail: map[string]any{"updated": true, "commits": 2, "attempts": 2}}
	if got, want := pullDetail(p, pulled), "main pulled, 2 new commits (2 attempts)"; got != want {
		t.Errorf("pull with retries: got %q, want %q", got, want)
	}
}

func TestFetchPullTrailerAndAttention(t *testing.T) {
	results := []Result{
		{Name: "repo-a", Status: StatusOK, Action: "fetch", Branch: "main",
			Detail: map[string]any{"updated": false, "updates": []RefUpdate{}}},
		{Name: "repo-b", Status: StatusOK, Action: "fetch", Branch: "main",
			Detail: map[string]any{"updated": true, "updates": []RefUpdate{{Ref: "origin/main", Kind: RefUpdated, Old: "a", New: "b"}}}},
		{Name: "repo-c", Status: StatusSkipped, Action: "fetch",
			Error: &ErrInfo{Code: CodeNotCloned, Message: "repository not cloned"}},
	}

	for _, command := range []string{"git fetch", "git pull"} {
		var buf bytes.Buffer
		tr := NewTextRenderer(&buf, command, NewPalette(false), NameWidth([]string{"repo-a", "repo-b", "repo-c"}))
		if tr.attention(results[0]) {
			t.Errorf("%s: repo-a should not get attention", command)
		}
		if !tr.attention(results[1]) {
			t.Errorf("%s: repo-b should get attention", command)
		}
		tr.Finish(results)
		out := buf.String()
		if !strings.Contains(out, "Updated: repo-b") {
			t.Errorf("%s: trailer missing, got %q", command, out)
		}
		if strings.Contains(out, "repo-a,") || strings.Contains(out, "repo-c") {
			t.Errorf("%s: trailer should list only updated repos, got %q", command, out)
		}
	}
}
