package main

import "fmt"

// cmdPublish is a STUB: the publishing mechanism for the library (private npm, GitHub Packages or
// another) is not decided yet, so it fails on purpose with exit code 3. Replace the body once decided.
func cmdPublish(args []string) error {
	pos, _, err := parseCmd("publish", "publish <repo>", args, true)
	if err != nil {
		return err
	}
	if len(pos) != 1 {
		return usagef("usage: ws publish <repo>")
	}
	w, err := openHere()
	if err != nil {
		return err
	}
	if _, ok := w.find(pos[0]); !ok {
		return failf("no repo %q in repos.txt", pos[0])
	}
	return &cliErr{exitNotImpl, "not_implemented", fmt.Sprintf(
		"publish %s: not implemented. The publishing mechanism (private npm, GitHub Packages or another) is not decided. Nothing was published.",
		pos[0])}
}
