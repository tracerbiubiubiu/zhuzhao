package repository

import "testing"

func TestRiskAssociationIdentities(t *testing.T) {
	first := associationIdentity{source: "scanner-a", fingerprint: associationFingerprint{"shared", "hash-1", 1}}
	other := associationIdentity{source: "scanner-b", fingerprint: associationFingerprint{"shared", "hash-2", 1}}
	for _, tc := range []struct {
		name  string
		right associationIdentity
		want  bool
	}{
		{"different feed and fingerprint", other, true},
		{"same feed", associationIdentity{source: first.source, fingerprint: other.fingerprint}, false},
		{"same fingerprint", associationIdentity{source: other.source, fingerprint: first.fingerprint}, false},
		{"missing source proof", associationIdentity{fingerprint: other.fingerprint}, false},
		{"manual registration", associationIdentity{manual: true, fingerprint: associationFingerprint{"manual", "server-key", 1}}, true},
		{"missing canonical key", associationIdentity{source: other.source, fingerprint: associationFingerprint{"shared", "", 1}}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if first.distinctFrom(tc.right) != tc.want || tc.right.distinctFrom(first) != tc.want {
				t.Fatal("unexpected pair eligibility")
			}
		})
	}
}
