package main

import (
	"errors"
	"path/filepath"
	"regexp"
	"strings"
)

var branchSegRe = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9._-]*$`)

// validBranch acepta nombres que se usan tal cual como carpeta branches/<rama>/: segmentos
// separados por "/", sin "..", sin rutas absolutas, sin segmentos vacíos ni con guion inicial
// (no se confunden con flags). Así `rm` nunca puede salir de branches/.
func validBranch(name string) error {
	switch {
	case name == "":
		return errors.New("falta el nombre de la rama")
	case name == "HEAD":
		return errors.New("HEAD no es un nombre de rama válido")
	case strings.Contains(name, "..") || strings.Contains(name, "//"):
		return errors.New("no puede contener \"..\" ni \"//\"")
	case strings.HasPrefix(name, "/") || strings.HasSuffix(name, "/") || strings.HasSuffix(name, "."):
		return errors.New("no puede empezar ni acabar en \"/\" o \".\"")
	}
	for _, seg := range strings.Split(name, "/") {
		if !branchSegRe.MatchString(seg) || strings.HasSuffix(seg, ".lock") {
			return errors.New("solo letras, números, \"_\", \".\" y \"-\" (y \"/\" entre segmentos)")
		}
	}
	return nil
}

// within dice si child está estrictamente dentro de parent.
func within(parent, child string) bool {
	rel, err := filepath.Rel(parent, child)
	return err == nil && rel != "." && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && !filepath.IsAbs(rel)
}
