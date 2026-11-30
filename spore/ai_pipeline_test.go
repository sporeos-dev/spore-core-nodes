package main

import "testing"

func TestAppendPipelineMetadataToFirstStage(t *testing.T) {
	tests := []struct {
		name string
		raw  string
		want string
	}{
		{
			name: "pipeline",
			raw:  "file.open | install",
			want: "file.open cwd=\"/Users/mh\" ~s1234 | install",
		},
		{
			name: "quoted pipe",
			raw:  `file.open text="a | b" | install`,
			want: `file.open text="a | b" cwd="/Users/mh" ~s1234 | install`,
		},
		{
			name: "structured pipe",
			raw:  `file.open data=[{text="a | b"}] | install`,
			want: `file.open data=[{text="a | b"}] cwd="/Users/mh" ~s1234 | install`,
		},
		{
			name: "single request",
			raw:  "file.open",
			want: "file.open cwd=\"/Users/mh\" ~s1234",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := appendPipelineMetadata(tt.raw, `cwd="/Users/mh" ~s1234`); got != tt.want {
				t.Fatalf("appendPipelineMetadata(%q) = %q, want %q", tt.raw, got, tt.want)
			}
		})
	}
}
