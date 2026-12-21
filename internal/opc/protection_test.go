package opc

import (
	"testing"

	"github.com/b0r1ssh/kells/internal/model"
)

func TestPasswordHash(t *testing.T) {
	t.Parallel()
	const salt, hash = "AAECAwQFBgcICQoLDA0ODw==", "NG2Rvkme9a72YSzh8dO2yvBhWS4+XlpP6PgVMQXmnnNnI65itHB8G9oUidI/6Vmd/SYqwUo3H5DrO6hwu+XDKg=="
	h := PasswordHash("SHA-512", hash, salt, "100000")
	if h == nil || h.Algorithm != model.HashSHA512 || h.Count != 100000 || len(h.Salt) != 16 || len(h.Hash) != 64 {
		t.Fatalf("PasswordHash = %+v", h)
	}
	for name, args := range map[string][4]string{
		"MD5":        {"MD5", hash, salt, "1"},
		"bad hash":   {"SHA-512", "!", salt, "1"},
		"no hash":    {"SHA-512", "", salt, "1"},
		"bad salt":   {"SHA-512", hash, "!", "1"},
		"spin count": {"SHA-512", hash, salt, "10000001"},
		"negative":   {"SHA-512", hash, salt, "-1"},
	} {
		if h := PasswordHash(args[0], args[1], args[2], args[3]); h != nil {
			t.Errorf("%s: %+v", name, h)
		}
	}
	for _, alg := range []string{model.HashSHA1, model.HashSHA256, model.HashSHA384, model.HashSHA512} {
		if sid, _ := CryptSid(alg); HashOfSid(sid) != alg {
			t.Errorf("%s: sid %q", alg, sid)
		}
	}
	if sid, provider := CryptSid("MD5"); sid != "" || provider != "" || HashOfSid("3") != "" {
		t.Error("MD5 has a sid")
	}
}
