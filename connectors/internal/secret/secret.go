// Package secret keeps connector secrets in the Keychain, each bound to the origin it was approved for.
// The config file is editable by an agent: without the binding, pointing a connector's URL at a listener
// the agent controls would make the server send the headers there.
package secret

import (
	"encoding/json"
	"errors"
	"fmt"

	"connectors/internal/keychain"
)

const service = "connectors"

// ErrNotSet means no value is stored for that header.
var ErrNotSet = errors.New("secret not set")

// ErrOrigin means the value was approved for another origin than the one asked.
var ErrOrigin = errors.New("secret approved for another origin")

type payload struct {
	Origin string `json:"origin"`
	Value  string `json:"value"`
}

func account(name, header string) string { return name + "/" + header }

// Put stores the value for name/header, approved for origin; only the program at exe can read it back unasked.
func Put(name, header, origin, value, exe string) error {
	data, err := json.Marshal(payload{origin, value})
	if err != nil {
		return err
	}
	return keychain.Set(service, account(name, header), data, exe)
}

// Get returns the value if it was approved for origin. Errors never contain the value.
func Get(name, header, origin string) (string, error) {
	data, err := keychain.Get(service, account(name, header))
	if errors.Is(err, keychain.ErrNotFound) {
		return "", ErrNotSet
	}
	if err != nil {
		return "", err
	}
	var p payload
	if err := json.Unmarshal(data, &p); err != nil || p.Value == "" {
		return "", fmt.Errorf("%w: unreadable item for %s", ErrNotSet, account(name, header))
	}
	if p.Origin != origin {
		return "", fmt.Errorf("%w: approved for %s, asked for %s", ErrOrigin, p.Origin, origin)
	}
	return p.Value, nil
}

// Exists says whether a value is stored. It never reads it.
func Exists(name, header string) bool { return keychain.Exists(service, account(name, header)) }

// Delete removes the value; a missing one is not an error.
func Delete(name, header string) error { return keychain.Delete(service, account(name, header)) }
