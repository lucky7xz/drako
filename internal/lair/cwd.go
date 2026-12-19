package lair

import (
	"fmt"
	"path/filepath"
	"strings"
)

// cwdPrefix starts every name --cwd-file may write: it keeps the flag off the
// config, the decks and the logs that live in the same folder.
const cwdPrefix = "cwd."

// CwdName turns the --cwd-file value into the name of a file directly in the
// config directory whose name starts with "cwd.". An absolute path must point
// there; a relative one is read as a name in the config directory, not in the
// folder drako starts or ends in. Anything else is refused.
func CwdName(configDir, arg string) (string, error) {
	name := filepath.Clean(arg)
	if filepath.IsAbs(name) {
		rel, err := filepath.Rel(filepath.Clean(configDir), name)
		if err != nil {
			return "", cwdRefused(configDir, arg)
		}
		name = rel
	}
	if !validCwdName(name) {
		return "", cwdRefused(configDir, arg)
	}
	return name, nil
}

// WriteCwd puts dir in name, a name CwdName returned, through the config
// directory's root: a name leaving it is refused, and a link there becomes a
// plain file without the place it pointed at being touched.
func WriteCwd(configDir, name, dir string) error {
	if !validCwdName(name) {
		return cwdRefused(configDir, name)
	}
	l, err := Open(configDir)
	if err != nil {
		return err
	}
	defer l.Close()
	return l.replaceFrom(name, strings.NewReader(dir), 0o600)
}

// validCwdName: one file directly in the config directory, named "cwd." and
// something more.
func validCwdName(name string) bool {
	return len(name) > len(cwdPrefix) && strings.HasPrefix(name, cwdPrefix) &&
		!strings.ContainsAny(name, `/\`)
}

func cwdRefused(configDir, arg string) error {
	return fmt.Errorf("--cwd-file must name a file called cwd.* directly in drako's folder (%s), got %q", configDir, arg)
}
