package reconstruction

import (
	"bytes"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// Studio links two local Go modules. Stage both from the same workspace
// and hash the companion's inputs too. Only the target module receives edits.
const prototypePath = "controller/apprentice/typesys-prototype"
const companionDir = ".skyra-companion"
const studioReplace = "replace skyra/typesys-prototype => ../" + prototypePath

func stageCompanion(r *os.Root, base, dir string, enc *json.Encoder) error {
	if base != "system" && base != prototypePath {
		return nil
	}
	mod, err := r.ReadFile("system/go.mod")
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if !bytes.HasPrefix(mod, []byte("module skyra/system\n")) {
		return nil
	}
	if !bytes.Contains(mod, []byte(studioReplace+"\n")) {
		// A standalone system module has no companion inputs.
		return nil
	}
	peer := "system"
	if base == "system" {
		peer = prototypePath
	}
	root, err := r.OpenRoot(peer)
	if err != nil {
		return err
	}
	defer root.Close()
	dest := filepath.Join(dir, companionDir)
	if err = os.Mkdir(dest, 0700); err != nil {
		return err
	}
	err = fs.WalkDir(root.FS(), ".", func(name string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			switch d.Name() {
			case ".git", ".skyra", ".lake", "build", ".build", "node_modules":
				return fs.SkipDir
			}
			return nil
		}
		if !d.Type().IsRegular() {
			return nil
		}
		switch filepath.Ext(name) {
		case ".go", ".star", ".yaml", ".md":
		default:
			if name != "go.mod" && name != "go.sum" && !fixture(name) {
				return nil
			}
		}
		data, err := root.ReadFile(name)
		if err != nil {
			return err
		}
		if err = enc.Encode([]string{"studio-peer-v1", peer, name, digest(data)}); err != nil {
			return err
		}
		file := filepath.Join(dest, name)
		if err = os.MkdirAll(filepath.Dir(file), 0700); err != nil {
			return err
		}
		return os.WriteFile(file, data, 0600)
	})
	if err != nil {
		return err
	}
	file, local := filepath.Join(dest, "go.mod"), ".."
	if base == "system" {
		file, local = filepath.Join(dir, "go.mod"), "./"+companionDir
	}
	staged, err := os.ReadFile(file)
	if err != nil {
		return err
	}
	if !bytes.Equal(staged, mod) {
		return errors.New("Studio module changed while staging")
	}
	return os.WriteFile(file, []byte(strings.Replace(string(mod), studioReplace, "replace skyra/typesys-prototype => "+local, 1)), 0600)
}

func studioBuildTarget(dir string) (string, string, string) {
	for _, base := range []string{dir, filepath.Join(dir, companionDir)} {
		if mod, err := os.ReadFile(filepath.Join(base, "go.mod")); err == nil && bytes.HasPrefix(mod, []byte("module skyra/system\n")) {
			return base, "./cmd/studio", "system-"
		}
	}
	return dir, "./experiment/studio", "92-"
}
