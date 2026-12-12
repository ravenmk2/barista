package workspace

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"barista/internal/configfile"
)

type Properties map[string]any

func (p Properties) String(key string) (string, bool) {
	v, ok := p[key]
	if !ok {
		return "", false
	}
	s, ok := v.(string)
	return s, ok
}

func (p Properties) Bool(key string) (bool, bool) {
	v, ok := p[key]
	if !ok {
		return false, false
	}
	b, ok := v.(bool)
	return b, ok
}

func (p Properties) Int(key string) (int, bool) {
	v, ok := p[key]
	if !ok {
		return 0, false
	}
	f, ok := v.(float64)
	if !ok || f != float64(int(f)) || f < 0 {
		return 0, false
	}
	return int(f), true
}

func LoadProperties(path string) (Properties, error) {
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return Properties{}, nil
	}
	if err != nil {
		return nil, &LoadError{Code: "CONFIG_ERROR", Message: fmt.Sprintf("cannot read %s: %v", filepath.ToSlash(path), err)}
	}
	var props map[string]any
	if err := configfile.Decode(data, &props); err != nil {
		return nil, &LoadError{Code: "CONFIG_ERROR", Message: fmt.Sprintf("invalid %s: %v", filepath.ToSlash(path), err)}
	}
	for k, v := range props {
		switch v.(type) {
		case string, float64, bool:
		default:
			return nil, &LoadError{Code: "CONFIG_ERROR", Message: fmt.Sprintf("%s: property %q must be a scalar (string, number or boolean)", filepath.ToSlash(path), k)}
		}
	}
	return props, nil
}

func SetProperty(path, key, value string) error {
	unlock, err := lockConfig(path)
	if err != nil {
		return err
	}
	defer unlock()
	doc := map[string]json.RawMessage{}
	data, err := os.ReadFile(path)
	switch {
	case os.IsNotExist(err):
	case err != nil:
		return &LoadError{Code: "CONFIG_ERROR", Message: fmt.Sprintf("cannot read %s: %v", filepath.ToSlash(path), err)}
	default:
		if err := configfile.Decode(data, &doc); err != nil {
			return &LoadError{Code: "CONFIG_ERROR", Message: fmt.Sprintf("invalid %s: %v", filepath.ToSlash(path), err)}
		}
	}
	doc[key], err = json.Marshal(value)
	if err != nil {
		return &LoadError{Code: "CONFIG_ERROR", Message: err.Error()}
	}
	out, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return &LoadError{Code: "CONFIG_ERROR", Message: fmt.Sprintf("cannot encode %s: %v", filepath.ToSlash(path), err)}
	}
	out = append(out, '\n')
	return writeFileAtomic(path, out)
}
