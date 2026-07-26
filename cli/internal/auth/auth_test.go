package auth

import (
	"strings"
	"testing"
)

func TestHash_EscapesDollar(t *testing.T) {
	h, err := Hash("hunter2", 0)
	if err != nil {
		t.Fatal(err)
	}
	// bcrypt hashes start with $2; doubling makes them $2.
	if !strings.HasPrefix(h, "$$2") {
		t.Errorf("hash not $-escaped: %q", h)
	}
	if strings.Count(h, "$$") == 0 {
		t.Errorf("expected $$ pairs in %q", h)
	}
}

func TestVerify_RoundTrip(t *testing.T) {
	h, err := Hash("s3cret", 4) // low cost for test speed
	if err != nil {
		t.Fatal(err)
	}
	if err := Verify("s3cret", h); err != nil {
		t.Errorf("Verify correct password failed: %v", err)
	}
	if err := Verify("wrong", h); err == nil {
		t.Error("Verify wrong password succeeded")
	}
}

func TestUnescape(t *testing.T) {
	in := "$$2a$$10$$abc"
	want := "$2a$10$abc"
	if got := Unescape(in); got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestIsBcrypt(t *testing.T) {
	cases := []struct {
		in   string
		want bool
	}{
		{"$$2a$$10$$abc", true},
		{"$2b$10$abc", true},
		{"$$apr1$$xyz", false},
		{"not-a-hash", false},
	}
	for _, c := range cases {
		if got := IsBcrypt(c.in); got != c.want {
			t.Errorf("IsBcrypt(%q) = %v, want %v", c.in, got, c.want)
		}
	}
}

func TestHashOrErr_Empty(t *testing.T) {
	if _, err := HashOrErr("", 0); err != ErrEmptyPassword {
		t.Errorf("got %v, want ErrEmptyPassword", err)
	}
}
