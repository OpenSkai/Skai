// Package pins fingerprints the built-in review programs at build time.
// Only host programs using these services bind this digest into approval.
package pins

import (
	"crypto/sha256"
	"embed"
	"fmt"
	"io/fs"
	"strings"
)

//go:embed kernel/run/pipeline.go kernel/capabilities/policy.go runtime/steps/*.go runtime/reconstruction/native/*.go runtime/reconstruction/native/*.star runtime/executables/studio/*.go runtime/executables/studio/conversion/*.go runtime/executables/studio/conversion/*.star runtime/project/*.go
var reviews embed.FS

var Review = fingerprint()

func fingerprint() string {
	hash := sha256.New()
	err := fs.WalkDir(reviews, ".", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		data, err := reviews.ReadFile(path)
		if err != nil {
			return err
		}
		fmt.Fprintf(hash, "%s %x\n", path, sha256.Sum256(data))
		return nil
	})
	if err != nil {
		panic(err)
	}
	return fmt.Sprintf("%x", hash.Sum(nil))
}
