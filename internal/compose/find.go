package compose

import (
	"cmp"
	"io/fs"
	"os"
	"path"
	"regexp"
	"slices"
	"strings"
)

const (
	maxFound = 30 // files of a kind
	maxDepth = 3  // directories
	maxSeen  = 20000
)

var filePattern = regexp.MustCompile(`^(docker-)?compose([.-][a-zA-Z0-9_.-]+)?\.ya?ml$`)

// usualFiles are the names that Compose looks for, the first one wins.
var usualFiles = []string{"compose.yaml", "compose.yml", "docker-compose.yml", "docker-compose.yaml"}

// Find lists the files of Compose and the Dockerfiles of a repository, the most
// likely ones first.
func Find(root *os.Root) (files, dockerfiles []string, err error) {
	seen := 0
	err = fs.WalkDir(root.FS(), ".", func(name string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if seen++; seen > maxSeen {
			return fs.SkipAll
		}
		base := path.Base(name)
		if d.IsDir() {
			if name != "." && (strings.HasPrefix(base, ".") || base == "node_modules" || strings.Count(name, "/") >= maxDepth) {
				return fs.SkipDir
			}
			return nil
		}
		switch {
		case filePattern.MatchString(base) && len(files) < maxFound:
			files = append(files, name)
		case (base == "Dockerfile" || strings.HasPrefix(base, "Dockerfile.") || strings.HasSuffix(base, ".Dockerfile")) && len(dockerfiles) < maxFound:
			dockerfiles = append(dockerfiles, name)
		}
		return nil
	})
	rank := func(name string) int {
		if i := slices.Index(usualFiles, path.Base(name)); i >= 0 {
			return i
		}
		return len(usualFiles)
	}
	slices.SortStableFunc(files, func(a, b string) int {
		return cmp.Or(cmp.Compare(strings.Count(a, "/"), strings.Count(b, "/")), cmp.Compare(rank(a), rank(b)), cmp.Compare(a, b))
	})
	slices.SortStableFunc(dockerfiles, func(a, b string) int {
		return cmp.Or(cmp.Compare(strings.Count(a, "/"), strings.Count(b, "/")), cmp.Compare(len(path.Base(a)), len(path.Base(b))), cmp.Compare(a, b))
	})
	return files, dockerfiles, err
}
