package lair

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"path/filepath"
	"strings"

	"github.com/lucky7xz/drako/internal/equip"
)

// shippedFile is one file drako ships and refresh may put back: its place in
// the config directory as the binary has it, and its content.
type shippedFile struct {
	rel  string // slash-separated, e.g. "inventory/ssh-101.profile.toml"
	data []byte
}

// shippedFiles lists every embedded bootstrap file but the settings template,
// which becomes the user's config.toml and is never refreshed.
func shippedFiles() ([]shippedFile, error) {
	var files []shippedFile
	err := fs.WalkDir(bootstrapFS, "bootstrap", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel := strings.TrimPrefix(p, "bootstrap/")
		if rel == "settings_template.toml" || rel == ConfigFileName {
			return nil
		}
		data, err := bootstrapFS.ReadFile(p)
		if err != nil {
			return err
		}
		files = append(files, shippedFile{rel: rel, data: data})
		return nil
	})
	return files, err
}

// livePlaces is where the user's copy of a shipped file may be: a deck lives
// equipped (config root) or stashed (inventory/), whichever folder it shipped
// in; anything else stays where it shipped.
func livePlaces(rel string) []string {
	if strings.HasSuffix(rel, equip.ProfileSuffix) {
		base := path.Base(rel)
		return []string{base, filepath.Join(InventoryDirName, base)}
	}
	return []string{filepath.FromSlash(rel)}
}

// DifferingBootstrap reports the shipped files the user has under the same
// name whose content differs from what this drako ships, by their place in
// the config directory ("core.profile.toml", "inventory/ssh-101.profile.toml",
// …). Files that are links come back apart, in links: refresh leaves them
// alone. A missing file is restore-bootstrap's business and is not reported.
func DifferingBootstrap(configDir string) (differ, links []string, err error) {
	l, err := Open(configDir)
	if err != nil {
		return nil, nil, err
	}
	defer l.Close()
	files, err := shippedFiles()
	if err != nil {
		return nil, nil, err
	}
	for _, f := range files {
		for _, live := range livePlaces(f.rel) {
			info, err := l.root.Lstat(live)
			switch {
			case errors.Is(err, fs.ErrNotExist):
				continue
			case err != nil:
				return nil, nil, l.explain(live, err)
			case info.Mode()&fs.ModeSymlink != 0:
				links = append(links, filepath.ToSlash(live))
				continue
			case !info.Mode().IsRegular():
				continue
			}
			data, err := l.read(live)
			if err != nil {
				return nil, nil, err
			}
			if !bytes.Equal(data, f.data) {
				differ = append(differ, filepath.ToSlash(live))
			}
		}
	}
	return differ, links, nil
}

// RefreshBootstrapFile replaces live, a file DifferingBootstrap reported, with
// the version this drako ships: the user's copy goes to the trash first, under
// a timestamped name, so nothing is lost. A deck stays where it is, equipped
// or stashed.
func RefreshBootstrapFile(configDir, live string) error {
	live = filepath.FromSlash(live)
	l, err := Open(configDir)
	if err != nil {
		return err
	}
	defer l.Close()
	files, err := shippedFiles()
	if err != nil {
		return err
	}
	for _, f := range files {
		for _, place := range livePlaces(f.rel) {
			if place == live {
				return l.refresh(live, f.data)
			}
		}
	}
	return fmt.Errorf("%s is not a file drako ships", filepath.ToSlash(live))
}

func (l *Lair) refresh(live string, data []byte) error {
	if l.isLink(live) {
		return fmt.Errorf("%s is a link, left alone", filepath.ToSlash(live))
	}
	if err := l.moveToTrash(live); err != nil {
		return err
	}
	wrote, err := l.writeNew(live, data)
	if err == nil && !wrote {
		err = fmt.Errorf("%s appeared again after it went to the trash; left alone", filepath.ToSlash(live))
	}
	return err
}
