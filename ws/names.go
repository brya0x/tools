package main

import (
	"errors"
	"path/filepath"
	"regexp"
	"strings"
)

var branchSegRe = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9._-]*$`)

// validBranch accepts names that are used as-is for the folder branches/<branch>/: segments
// separated by "/", no "..", no absolute paths, no empty segments, no leading dash (so they
// are never mistaken for flags). This keeps `rm` inside branches/.
func validBranch(name string) error {
	switch {
	case name == "":
		return errors.New("missing branch name")
	case name == "HEAD":
		return errors.New("HEAD is not a valid branch name")
	case strings.Contains(name, "..") || strings.Contains(name, "//"):
		return errors.New("must not contain \"..\" or \"//\"")
	case strings.HasPrefix(name, "/") || strings.HasSuffix(name, "/") || strings.HasSuffix(name, "."):
		return errors.New("must not start or end with \"/\" or \".\"")
	}
	for _, seg := range strings.Split(name, "/") {
		if !branchSegRe.MatchString(seg) || strings.HasSuffix(seg, ".lock") {
			return errors.New("only letters, digits, \"_\", \".\" and \"-\" are allowed (and \"/\" between segments)")
		}
	}
	return nil
}

// within reports whether child is strictly inside parent.
func within(parent, child string) bool {
	rel, err := filepath.Rel(parent, child)
	return err == nil && rel != "." && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && !filepath.IsAbs(rel)
}
