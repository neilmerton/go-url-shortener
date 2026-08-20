package shortener

import (
	"regexp"
	"testing"
)

func TestGenerateCode(t *testing.T) {
	valid := regexp.MustCompile(`^[0-9A-Za-z]{7}$`)

	seen := make(map[string]bool)
	for i := 0; i < 100; i++ {
		code, err := GenerateCode()
		if err != nil {
			t.Fatalf("GenerateCode returned error: %v", err)
		}
		if !valid.MatchString(code) {
			t.Fatalf("GenerateCode returned malformed code: %q", code)
		}
		seen[code] = true
	}
	if len(seen) < 95 {
		t.Fatalf("expected mostly unique codes across 100 generations, got %d unique", len(seen))
	}
}

func TestValidateURL(t *testing.T) {
	cases := []struct {
		name    string
		url     string
		wantErr bool
	}{
		{"valid https", "https://example.com/path", false},
		{"valid http", "http://example.com", false},
		{"missing scheme", "example.com", true},
		{"unsupported scheme", "ftp://example.com", true},
		{"empty", "", true},
		{"scheme only", "https://", true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := ValidateURL(tc.url)
			if (err != nil) != tc.wantErr {
				t.Fatalf("ValidateURL(%q) error = %v, wantErr %v", tc.url, err, tc.wantErr)
			}
		})
	}
}

func TestValidateAlias(t *testing.T) {
	cases := []struct {
		name    string
		alias   string
		wantErr bool
	}{
		{"valid", "my-link_1", false},
		{"too short", "ab", true},
		{"too long", repeat("a", 33), true},
		{"invalid chars", "my link!", true},
		{"minimum length", "abc", false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := ValidateAlias(tc.alias)
			if (err != nil) != tc.wantErr {
				t.Fatalf("ValidateAlias(%q) error = %v, wantErr %v", tc.alias, err, tc.wantErr)
			}
		})
	}
}

func repeat(s string, n int) string {
	out := make([]byte, 0, n*len(s))
	for i := 0; i < n; i++ {
		out = append(out, s...)
	}
	return string(out)
}
