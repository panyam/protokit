package fields

import "testing"

func TestIsNumericKind(t *testing.T) {
	tests := []struct {
		name     string
		kind     string
		expected bool
	}{
		{"int32", "int32", true},
		{"int64", "int64", true},
		{"uint32", "uint32", true},
		{"uint64", "uint64", true},
		{"sint32", "sint32", true},
		{"sint64", "sint64", true},
		{"fixed32", "fixed32", true},
		{"fixed64", "fixed64", true},
		{"sfixed32", "sfixed32", true},
		{"sfixed64", "sfixed64", true},
		{"float", "float", true},
		{"double", "double", true},
		{"string", "string", false},
		{"bool", "bool", false},
		{"bytes", "bytes", false},
		{"message", "message", false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := IsNumericKind(tt.kind)
			if result != tt.expected {
				t.Errorf("IsNumericKind(%q) = %v; want %v",
					tt.kind, result, tt.expected)
			}
		})
	}
}

func TestNormalizeNumericKind(t *testing.T) {
	tests := []struct {
		name     string
		kind     string
		expected string
	}{
		{"int32", "int32", "int32"},
		{"sint32", "sint32", "int32"},
		{"sfixed32", "sfixed32", "int32"},
		{"int64", "int64", "int64"},
		{"sint64", "sint64", "int64"},
		{"sfixed64", "sfixed64", "int64"},
		{"uint32", "uint32", "uint32"},
		{"fixed32", "fixed32", "uint32"},
		{"uint64", "uint64", "uint64"},
		{"fixed64", "fixed64", "uint64"},
		{"float", "float", "float32"},
		{"double", "double", "float64"},
		{"string", "string", "string"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := NormalizeNumericKind(tt.kind)
			if result != tt.expected {
				t.Errorf("NormalizeNumericKind(%q) = %q; want %q",
					tt.kind, result, tt.expected)
			}
		})
	}
}
