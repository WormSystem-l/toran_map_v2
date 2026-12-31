package proxy

import "testing"

func TestMaskConnectionString(t *testing.T) {
	cases := map[string]string{
		"root:s3cr3t@10.0.0.1:22":      "root:***@10.0.0.1:22",
		"admin:p@ss:word@1.2.3.4:2222": "admin:***@1.2.3.4:2222",
		"no-at-sign":                   "no-at-sign",
		"user@host:22":                 "user@host:22",
	}
	for in, want := range cases {
		if got := MaskConnectionString(in); got != want {
			t.Errorf("MaskConnectionString(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestParseConnectionStringErrorDoesNotLeakPassword(t *testing.T) {
	_, err := ParseConnectionString("root:s3cr3t@")
	if err == nil {
		t.Fatal("expected an error for a missing host:port")
	}
	if contains(err.Error(), "s3cr3t") {
		t.Fatalf("password leaked in error message: %s", err.Error())
	}
}

func contains(s, sub string) bool {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}
