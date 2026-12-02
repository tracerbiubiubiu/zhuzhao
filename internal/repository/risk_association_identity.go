package repository

// The three columns form the unique key of risk_families (migration 89).
type associationFingerprint struct {
	scope   string
	hash    string
	version int
}

type associationIdentity struct {
	fingerprint associationFingerprint
	source      string
	manual      bool
}

func (i associationIdentity) known() bool {
	hasSource := i.source != ""
	validFingerprint := i.fingerprint.scope != "" && i.fingerprint.hash != "" && i.fingerprint.version > 0
	return validFingerprint && i.manual != hasSource
}

func (i associationIdentity) distinctFrom(j associationIdentity) bool {
	return i.known() && j.known() && (i.manual != j.manual || i.source != j.source) && i.fingerprint != j.fingerprint
}
