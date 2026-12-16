package repository

import "testing"

func TestFormatPublicDisplayName(t *testing.T) {
	tests := []struct {
		in   string
		want string
	}{
		{"María González", "María G."},
		{"  juan   perez  ", "juan P."},
		{"Lucía", "Lucía"},
		{"   ", "Cliente"},
		{"", "Cliente"},
	}

	for _, tc := range tests {
		got := FormatPublicDisplayName(tc.in)
		if got != tc.want {
			t.Errorf("FormatPublicDisplayName(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestMatchesOrderVerification(t *testing.T) {
	tests := []struct {
		name  string
		input string
		dni   string
		phone string
		want  bool
	}{
		{"exact DNI with dots", "38.123.456", "38123456", "+54 9 11 5555-7890", true},
		{"wrong DNI", "38123457", "38123456", "+54 9 11 5555-7890", false},
		{"phone last 4 digits", "7890", "38123456", "+54 9 11 5555-7890", true},
		{"wrong last 4 digits", "7891", "38123456", "+54 9 11 5555-7890", false},
		{"full phone normalized", "5491155557890", "", "+54 9 11 5555-7890", true},
		{"too short input", "890", "38123456", "+54 9 11 5555-7890", false},
		{"empty input", "", "38123456", "+54 9 11 5555-7890", false},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := MatchesOrderVerification(tc.input, tc.dni, tc.phone)
			if got != tc.want {
				t.Errorf("MatchesOrderVerification(%q, %q, %q) = %v, want %v", tc.input, tc.dni, tc.phone, got, tc.want)
			}
		})
	}
}

