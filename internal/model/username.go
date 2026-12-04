package model

import "math/rand/v2"

const (
	usernameAlphabet = "abcdefghijklmnopqrstuvwxyz0123456789"
	usernameSuffix   = 8
)

// RandomUsername returns a placeholder username such as "user_k3j9x2ab" for a new account.
// People pick their own username on the profile page.
func RandomUsername() string {
	b := make([]byte, usernameSuffix)
	for i := range b {
		b[i] = usernameAlphabet[rand.IntN(len(usernameAlphabet))]
	}
	return "user_" + string(b)
}
