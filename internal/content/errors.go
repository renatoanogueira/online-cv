package content

import (
	"errors"
	"fmt"
	"strings"

	"go.yaml.in/yaml/v4"
)

// These messages go to the CI log: they carry file, line and field, never the
// value. That is why the library's text, which quotes the file, is not passed on.
func yamlError(path string, err error) error {
	var many *yaml.LoadErrors
	if errors.As(err, &many) {
		var list []error
		for _, e := range many.Errors {
			list = append(list, lineError(path, e))
		}
		return errors.Join(list...)
	}
	var one *yaml.LoadError
	if errors.As(err, &one) {
		return lineError(path, one)
	}
	return fmt.Errorf("%s: invalid YAML", path)
}

func lineError(path string, e *yaml.LoadError) error {
	reason := "invalid YAML"
	switch {
	case strings.Contains(e.Message, "single document"):
		return fmt.Errorf("%s: the file must have a single document", path)
	case strings.Contains(e.Message, "not found in type"):
		reason = "unknown field"
	case strings.Contains(e.Message, "already defined"):
		reason = "repeated key"
	case strings.Contains(e.Message, "cannot construct"):
		reason = "wrong value type"
	}
	return fmt.Errorf("%s: line %d: %s", path, e.Mark.Line, reason)
}

// block identifies by position: the id is a value from the file.
func block(section string, i int) string {
	return fmt.Sprintf("%s[%d]", section, i)
}
