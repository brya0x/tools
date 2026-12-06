package cli

import "grove/internal/msg"

// cmdPublish is a STUB: the publishing mechanism for the library (private npm, GitHub Packages or
// another) is not decided yet, so it fails on purpose with exit code 3. Replace the body once decided.
func cmdPublish(args []string) error {
	pos, _, err := parseCmd("publish", "usage.publish", args, true)
	if err != nil {
		return err
	}
	if len(pos) != 1 {
		return badUsage("usage.publish")
	}
	w, err := openHere()
	if err != nil {
		return err
	}
	if _, ok := w.Find(pos[0]); !ok {
		return failf("err.no_repo", pos[0])
	}
	return &cliErr{exitNotImpl, "not_implemented", msg.T("err.publish", pos[0])}
}
