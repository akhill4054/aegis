package database

import "testing"

func TestBuildPostgresURL(t *testing.T) {
	tests := []struct {
		name    string
		raw     string
		want    string
		wantErr bool
	}{
		{name: "empty", raw: "   ", wantErr: true},
		{name: "passthrough postgres scheme", raw: "postgres://u:p@localhost:5432/db", want: "postgres://u:p@localhost:5432/db"},
		{name: "passthrough postgresql scheme", raw: "postgresql://u:p@localhost:5432/db", want: "postgresql://u:p@localhost:5432/db"},
		{name: "libpq key value", raw: "host=localhost port=5432 user=app password=secret dbname=aegis", want: "postgresql://app:secret@localhost:5432/aegis"},
		{name: "libpq without password", raw: "host=localhost user=app dbname=aegis", want: "postgresql://app@localhost/aegis"},
		{name: "invalid pair", raw: "host=localhost badparam", wantErr: true},
		{name: "invalid port", raw: "host=localhost port=abc", wantErr: true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := BuildPostgresURL(tc.raw)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("expected error for %q", tc.raw)
				}
				return
			}
			if err != nil || got != tc.want {
				t.Fatalf("BuildPostgresURL(%q) = (%q, %v), want (%q, nil)", tc.raw, got, err, tc.want)
			}
		})
	}
}
