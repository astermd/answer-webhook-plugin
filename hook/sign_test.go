package hook

import (
	"testing"
	"time"
)

// The example documented in the README; receivers in other languages can test against it.
const (
	vectorSecret    = "example-secret"
	vectorTimestamp = 1764500000
	vectorBody      = `{"event":"ping","boot_id":"b1","last_seq":0}`
	vectorSignature = "v1=e65e447e0eff7412d52175554aa2144b9fb094bdd87d67a44a1a9f7759e92945"
)

func TestSignMatchesTheDocumentedExample(t *testing.T) {
	got := Sign(vectorSecret, vectorTimestamp, []byte(vectorBody))
	if got != vectorSignature {
		t.Errorf("Sign() = %q, want %q", got, vectorSignature)
	}
}

func TestAnyChangeGivesAnotherSignature(t *testing.T) {
	cases := []struct {
		name      string
		secret    string
		timestamp int64
		body      string
	}{
		{"another secret", "another-secret", vectorTimestamp, vectorBody},
		{"another timestamp", vectorSecret, vectorTimestamp + 1, vectorBody},
		{"one more byte in the body", vectorSecret, vectorTimestamp, vectorBody + " "},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := Sign(tc.secret, tc.timestamp, []byte(tc.body)); got == vectorSignature {
				t.Errorf("Sign() = %q, the same as the original", got)
			}
		})
	}
}

func TestVerify(t *testing.T) {
	at := time.Unix(vectorTimestamp, 0)
	stamp := "1764500000"
	cases := []struct {
		name      string
		now       time.Time
		timestamp string
		signature string
		body      string
		want      error
	}{
		{"valid", at, stamp, vectorSignature, vectorBody, nil},
		{"valid, 4 minutes late", at.Add(4 * time.Minute), stamp, vectorSignature, vectorBody, nil},
		{"too old", at.Add(6 * time.Minute), stamp, vectorSignature, vectorBody, ErrStale},
		{"from the future", at.Add(-6 * time.Minute), stamp, vectorSignature, vectorBody, ErrStale},
		{"no timestamp", at, "", vectorSignature, vectorBody, ErrBadTimestamp},
		{"body changed", at, stamp, vectorSignature, vectorBody + " ", ErrBadSignature},
		{"no signature", at, stamp, "", vectorBody, ErrBadSignature},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if err := verifyAt(tc.now, vectorSecret, tc.timestamp, tc.signature, []byte(tc.body), 0); err != tc.want {
				t.Errorf("verify = %v, want %v", err, tc.want)
			}
		})
	}
}
