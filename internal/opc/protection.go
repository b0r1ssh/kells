package opc

import (
	"encoding/base64"
	"strconv"
	"strings"

	"github.com/b0r1ssh/kells/internal/model"
)

// The cryptAlgorithmSid of each hash of Office, as docx and pptx files
// name the hash of a password the old way, with the provider of its
// cryptography.
var cryptSids = []struct {
	algorithm, sid, provider string
}{
	{model.HashSHA1, "4", "rsaFull"},
	{model.HashSHA256, "12", "rsaAES"},
	{model.HashSHA384, "13", "rsaAES"},
	{model.HashSHA512, "14", "rsaAES"},
}

// CryptSid returns the cryptAlgorithmSid of the hash of Office named
// algorithm, and the provider of its cryptography; "" for another.
func CryptSid(algorithm string) (sid, provider string) {
	for _, c := range cryptSids {
		if c.algorithm == algorithm {
			return c.sid, c.provider
		}
	}
	return "", ""
}

// HashOfSid returns the hash of Office that a cryptAlgorithmSid names, ""
// for another.
func HashOfSid(sid string) string {
	for _, c := range cryptSids {
		if c.sid == strings.TrimSpace(sid) {
			return c.algorithm
		}
	}
	return ""
}

// maxCount bounds the iterations of a hash read, as [MS-OFFCRYPTO] bounds
// the spin count.
const maxCount = 10_000_000

// PasswordHash returns the hash of a password that the attributes of an
// element give: the name of its algorithm, the hash and the salt in
// base64, the iterations; nil when one is missing, damaged, or names a
// hash that is not of Office.
func PasswordHash(algorithm, hash, salt, count string) *model.PasswordHash {
	h := &model.PasswordHash{Algorithm: strings.TrimSpace(algorithm)}
	var err error
	if h.Hash, err = base64.StdEncoding.DecodeString(strings.TrimSpace(hash)); err != nil || len(h.Hash) == 0 {
		return nil
	}
	if h.Salt, err = base64.StdEncoding.DecodeString(strings.TrimSpace(salt)); err != nil {
		return nil
	}
	if h.Count, err = strconv.Atoi(strings.TrimSpace(count)); err != nil || h.Count < 0 || h.Count > maxCount || !h.Office() {
		return nil
	}
	return h
}
