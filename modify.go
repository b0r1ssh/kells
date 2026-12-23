package kells

import (
	"fmt"

	"github.com/b0r1ssh/kells/internal/crypt/protect"
	"github.com/b0r1ssh/kells/internal/model"
)

// modifyPassword returns the hashes files keep of password, asked before
// they are changed: none for an empty password.
func modifyPassword(password string) ([]model.PasswordHash, error) {
	if password == "" {
		return nil, nil
	}
	hs, err := protect.New(password)
	if err != nil {
		return nil, fmt.Errorf("kells: hashing the password: %w", err)
	}
	return hs, nil
}
