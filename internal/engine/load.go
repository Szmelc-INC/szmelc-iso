package engine

import (
	"bytes"
	"fmt"

	"github.com/BurntSushi/toml"

	"github.com/Szmelc-INC/szmelc-iso/internal/spec"
)

// Load merges a config and decodes it into its typed form (no defaults
// applied). Type mismatches are reported with the key at fault.
func Load(path string) (spec.Config, []string, error) {
	var c spec.Config
	m, files, err := resolveConfig(path)
	if err != nil {
		return c, nil, err
	}
	var buf bytes.Buffer
	if err := toml.NewEncoder(&buf).Encode(m); err != nil {
		return c, files, fmt.Errorf("%s: %w", path, err)
	}
	if _, err := toml.Decode(buf.String(), &c); err != nil {
		return c, files, fmt.Errorf("%s: %w", path, err)
	}
	return c, files, nil
}
