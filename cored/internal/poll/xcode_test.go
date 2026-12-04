package poll

import "testing"

func TestXcodeAncestryRequiresKnownIncarnations(t *testing.T) {
	for _, tc := range []struct {
		name                    string
		parentStart, childStart int64
		want                    bool
	}{
		{"live", 100, 200, true}, {"reused parent", 300, 200, false},
		{"unknown parent", 0, 200, false}, {"unknown child", 100, 0, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			nodes := map[int32]processNode{10: {parent: 1, start: tc.parentStart, kind: "XCODE_BUILD"}, 11: {parent: 10, start: tc.childStart}}
			if got := xcodeAnchorAncestor(11, nodes); got != tc.want {
				t.Errorf("got %t want %t", got, tc.want)
			}
		})
	}
	nodes := map[int32]processNode{10: {parent: 1, start: 100, kind: "XCODE_BUILD"}, 11: {parent: 1, start: 200}}
	if xcodeAnchorAncestor(11, nodes) {
		t.Fatal("orphan adopted an unrelated build")
	}
}
