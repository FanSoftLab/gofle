package remote

import "testing"

func TestHostPort(t *testing.T) {
	for _, tc := range []struct{ host, joined, noPort string }{
		{"example.com", "example.com:22", "example.com"},
		{"::1", "[::1]:22", "[::1]"},
		{"[::1]", "[::1]:22", "[::1]"},
	} {
		if got := HostPort(tc.host, 22); got != tc.joined {
			t.Errorf("HostPort(%q) = %q, want %q", tc.host, got, tc.joined)
		}

		if got := URLHost(tc.host, 0); got != tc.noPort {
			t.Errorf("URLHost(%q, 0) = %q, want %q", tc.host, got, tc.noPort)
		}
	}
}
