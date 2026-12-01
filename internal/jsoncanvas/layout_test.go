package jsoncanvas

import "testing"

func TestAutoLayout_OutputsNonNullArrays(t *testing.T) {
	cases := []struct {
		name string
		doc  string
	}{
		{"empty object", `{}`},
		{"missing edges", `{"nodes":[]}`},
		{"null edges", `{"nodes":[],"edges":null}`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			out, nodeCount, edgeCount, err := AutoLayout([]byte(tc.doc), "dot")
			if err != nil {
				t.Fatalf("AutoLayout: %v", err)
			}
			if nodeCount != 0 || edgeCount != 0 {
				t.Fatalf("counts = (%d, %d), want (0, 0)", nodeCount, edgeCount)
			}
			if err := Validate(out); err != nil {
				t.Fatalf("AutoLayout output failed Validate: %v\n%s", err, out)
			}
		})
	}
}
