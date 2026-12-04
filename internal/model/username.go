package model

import (
	"crypto/rand"
	"strings"
)

// usernameSuffix is how many random characters follow "user_".
const usernameSuffix = 8

// RandomUsername returns a placeholder username such as "user_k3j9x2ab" for a new account.
// People pick their own username on the profile page. The suffix uses the letters a-z and the
// digits 2-7.
func RandomUsername() string {
	return "user_" + strings.ToLower(rand.Text()[:usernameSuffix])
}
