package conflict

import "strings"

type FileOverlapAnalyzer struct {
	depth int
}

func NewFileOverlapAnalyzer(depth int) *FileOverlapAnalyzer {
	return &FileOverlapAnalyzer{depth: depth}
}

func (a *FileOverlapAnalyzer) Conflicts(aFiles, bFiles []string) bool {
	bExact := make(map[string]bool, len(bFiles))
	bPrefixes := make(map[string]bool, len(bFiles))

	for _, f := range bFiles {
		bExact[f] = true
		if prefix := directoryPrefix(f, a.depth); prefix != "" {
			bPrefixes[prefix] = true
		}
	}

	for _, f := range aFiles {
		if bExact[f] {
			return true
		}
		if prefix := directoryPrefix(f, a.depth); prefix != "" {
			if bPrefixes[prefix] {
				return true
			}
		}
	}

	return false
}

func directoryPrefix(path string, depth int) string {
	segments := strings.Split(path, "/")
	if len(segments) <= depth {
		return ""
	}
	return strings.Join(segments[:depth], "/")
}
