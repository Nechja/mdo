package secrets

import (
	"bytes"
	"path"
	"regexp"
)

var names = regexp.MustCompile(`(?i)^(id_(rsa|dsa|ecdsa|ed25519)(_sk)?|.*\.(pem|key|p12|pfx|jks|keystore|kdbx|gpg|ppk)|credentials(\.json)?|secrets?\.(json|ya?ml|toml)|\.(env|netrc|pgpass|npmrc|pypirc)(\..*)?|.*_(rsa|ed25519)|service[-_]account.*\.json)$`)

func Name(p string) bool {
	return names.MatchString(path.Base(p))
}

var markers = [][]byte{
	[]byte("PRIVATE KEY-----"),
	[]byte("BEGIN PGP PRIVATE KEY BLOCK"),
	[]byte("BEGIN OPENSSH PRIVATE KEY"),
}

func Content(data []byte) bool {
	for _, m := range markers {
		if bytes.Contains(data, m) {
			return true
		}
	}
	return false
}
