package cli

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
)

// The token is kept per server, sealed by the system where it can
// (token_windows.go) and in a file only this user can read elsewhere.

func tokenFile() (string, error) {
	dir := os.Getenv(dirEnv)
	if dir == "" {
		config, err := os.UserConfigDir()
		if err != nil {
			return "", err
		}
		dir = filepath.Join(config, "next-search-cli")
	}
	return filepath.Join(dir, "tokens.json"), nil
}

func readTokens() (map[string][]byte, string, error) {
	file, err := tokenFile()
	if err != nil {
		return nil, "", err
	}
	tokens := map[string][]byte{}
	raw, err := os.ReadFile(file)
	if errors.Is(err, fs.ErrNotExist) {
		return tokens, file, nil
	}
	if err != nil {
		return nil, file, err
	}
	if json.Unmarshal(raw, &tokens) != nil {
		return map[string][]byte{}, file, nil // damaged: sign in again
	}
	return tokens, file, nil
}

func loadToken(server string) (string, error) {
	tokens, _, err := readTokens()
	if err != nil {
		return "", err
	}
	sealed, ok := tokens[server]
	if !ok {
		return "", errSignIn
	}
	token, err := unseal(sealed)
	if err != nil {
		return "", errSignIn // copied from another computer or account
	}
	return string(token), nil
}

// saveToken keeps the token for server; "" forgets it.
func saveToken(server, token string) error {
	tokens, file, err := readTokens()
	if err != nil {
		return err
	}
	if token == "" {
		delete(tokens, server)
	} else if tokens[server], err = seal([]byte(token)); err != nil {
		return err
	}
	raw, err := json.Marshal(tokens)
	if err != nil {
		return err
	}
	return writeFile(file, raw)
}
