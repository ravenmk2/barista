package jdk

import (
	"os"
	"regexp"
	"strconv"
	"strings"
	"unicode"

	"barista/internal/workspace"
)

var distroAlias = map[string]string{
	"tem": "temurin", "temurin": "temurin",
	"ms": "microsoft", "microsoft": "microsoft",
	"cor": "corretto", "corretto": "corretto",
	"zul": "zulu", "zulu": "zulu",
	"grl": "graalvm", "graalvm": "graalvm",
}

var (
	numPrefix    = regexp.MustCompile(`^\d+(?:\.\d+)*`)
	numAnywhere  = regexp.MustCompile(`\d+(?:\.\d+)*`)
	tokenDivider = func(r rune) bool { return r == '-' || r == '@' || unicode.IsSpace(r) }
)

func ParseJavaVersionFile(content string) (major int, distro string, ok bool) {
	s := strings.TrimSpace(content)
	if s == "" {
		return 0, "", false
	}
	num := ""
	for _, tok := range strings.FieldsFunc(s, tokenDivider) {
		if d, is := distroAlias[strings.ToLower(tok)]; is {
			if distro == "" {
				distro = d
			}
			continue
		}
		if num == "" {
			num = numPrefix.FindString(tok)
		}
	}
	if num == "" {
		num = numAnywhere.FindString(s)
	}
	if num == "" {
		return 0, "", false
	}
	segs := strings.Split(num, ".")
	lead := segs[0]
	if lead == "1" && len(segs) > 1 {
		lead = segs[1]
	}
	major, err := strconv.Atoi(lead)
	if err != nil || major < 1 {
		return 0, "", false
	}
	return major, distro, true
}

func ResolveJavaVersionSpec(reg *Registry, major int, distro string) (*Entry, string) {
	if distro != "" {
		name := distro + strconv.Itoa(major)
		if e := reg.Find(name); e != nil {
			return e, name
		}
	}
	spec := strconv.Itoa(major)
	entry, _, e := reg.Resolve(spec)
	if e != nil {
		return nil, spec
	}
	return entry, spec
}

type JavaVersion struct {
	Major   int
	Distro  string
	Version string
	File    string
}

func ReadJavaVersion(content, path string) JavaVersion {
	major, distro, ok := ParseJavaVersionFile(content)
	if !ok {
		return JavaVersion{}
	}
	value := strings.TrimSpace(content)
	if distro != "" || strings.ContainsAny(value, " \t\r\n") {
		value = numAnywhere.FindString(value)
	}
	if value == strconv.Itoa(major) || value == "1."+strconv.Itoa(major) {
		value = ""
	}
	return JavaVersion{Major: major, Distro: distro, Version: value, File: path}
}

func DetectJavaVersionFile(cwd, wsRoot string) JavaVersion {
	boundary := wsRoot
	if gitRoot, ok := workspace.FindGitRoot(cwd, wsRoot); ok {
		boundary = gitRoot
	} else if wsRoot == "" {
		boundary = cwd
	}
	path, ok := workspace.FindUpward(cwd, boundary, ".java-version")
	if !ok {
		return JavaVersion{}
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return JavaVersion{}
	}
	return ReadJavaVersion(string(data), path)
}

func (v JavaVersion) Resolve(reg *Registry, props workspace.Properties) (*Entry, string) {
	fallback, spec := ResolveJavaVersionSpec(reg, v.Major, v.Distro)
	if v.Version == "" {
		return fallback, spec
	}
	preferred, _ := props.String("jdk")
	var best *Entry
	for i := range reg.JDKs {
		e := &reg.JDKs[i]
		if e.Major != v.Major || e.Version != v.Version {
			continue
		}
		if v.Distro != "" && e.Name == v.Distro+strconv.Itoa(v.Major) {
			return e, e.Name
		}
		if best == nil || e.Name == preferred || (e == fallback && best.Name != preferred) {
			best = e
		}
	}
	if best != nil {
		return best, best.Name
	}
	return fallback, spec
}
