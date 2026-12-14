package platform_test

import (
	"encoding/json"
	"testing"

	"inventaris-kantor.local/internal/platform"
)

type patch struct {
	Name platform.Optional[string] `json:"name"`
}

func TestOptional(t *testing.T) {
	cases := []struct {
		body           string
		set, null      bool
		value          string
		wantDecodeFail bool
	}{
		{body: `{}`},
		{body: `{"name":null}`, set: true, null: true},
		{body: `{"name":"a"}`, set: true, value: "a"},
		{body: `{"name":1}`, wantDecodeFail: true},
	}
	for _, tc := range cases {
		t.Run(tc.body, func(t *testing.T) {
			var p patch
			err := json.Unmarshal([]byte(tc.body), &p)
			if tc.wantDecodeFail {
				if err == nil {
					t.Fatal("decode succeeded")
				}
				return
			}
			if err != nil {
				t.Fatalf("decode: %v", err)
			}
			if p.Name.Set != tc.set || p.Name.Null != tc.null || p.Name.Value != tc.value {
				t.Fatalf("got %+v", p.Name)
			}
			if ptr := p.Name.Ptr(); (ptr != nil) != (tc.set && !tc.null) {
				t.Fatalf("Ptr() = %v", ptr)
			}
		})
	}
}
