package secrets

import (
	"strings"
	"testing"
)

func TestNamesThatLookSecret(t *testing.T) {
	for _, name := range []string{"id_rsa", "keys/id_ed25519", "tls.KEY", "cert.pem", ".env", ".env.local", "credentials.json", "secrets.yaml", "deploy_rsa", "vault.kdbx", "ops/service-account-prod.json"} {
		if !Name(name) {
			t.Errorf("%s should look secret", name)
		}
	}
	for _, name := range []string{"plan.md", "env.md", "keynote.md", "id_rsa.pub", "credentials.md", "monkey.md", "secrets/list.md"} {
		if Name(name) {
			t.Errorf("%s should not look secret", name)
		}
	}
}

func TestContentWithAPrivateKey(t *testing.T) {
	for _, key := range []string{
		"-----BEGIN OPENSSH PRIVATE KEY-----\nAAAA\n-----END OPENSSH PRIVATE KEY-----\n",
		"-----BEGIN RSA PRIVATE KEY-----\nAAAA\n",
		"-----BEGIN PGP PRIVATE KEY BLOCK-----\nAAAA\n",
	} {
		if !Content([]byte(strings.Repeat("filler\n", 5000) + key)) {
			t.Errorf("missed %q", key[:30])
		}
	}
	for _, text := range []string{"# Notes about private keys\n", "BEGIN PUBLIC KEY", ""} {
		if Content([]byte(text)) {
			t.Errorf("%q should not look secret", text)
		}
	}
}
