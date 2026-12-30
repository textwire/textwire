package textwire

import (
	"fmt"
	"path/filepath"
	"testing"

	"github.com/textwire/textwire/v6/config"
	"github.com/textwire/textwire/v6/pkg/fail"
)

func TestMaxLoopIterations(t *testing.T) {
	resetConfig(t)
	Configure(&config.Config{MaxLoopIterations: 2})

	cases := []struct {
		name, input, want, overLimit string
	}{
		{"for at limit", "@for(i = 0; i < 2; i++)x@end", "xx", ""},
		{"for over limit", "@for(i = 0; i < 3; i++)x@end", "", "@for"},
		{"each over limit", "@each(i in [1,2,3]){{ i }}@end", "", "@each"},
		{"break early", "@each(i in [1,2,3]){{ i }}@break@end", "1", ""},
		{"continue counts", "@each(i in [1,2,3])@continue@end", "", "@each"},
		{"empty", "@each(i in [])x@else-empty@end", "-empty", ""},
		{"nested", "@for(i = 0; i < 2; i++)@each(j in [1,2]){{ j }}@end@end", "1212", ""},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, failure := EvaluateString(tc.input, nil)
			if tc.overLimit != "" {
				want := fmt.Sprintf(fail.ErrMaxLoopIterations, tc.overLimit, 2)
				if failure == nil || failure.Message() != want || failure.Pos() == nil {
					t.Fatalf("expected positioned error %q, got %v", want, failure)
				}
				return
			}
			if failure != nil || got != tc.want {
				t.Fatalf("expected %q, got %q, error %v", tc.want, got, failure)
			}
		})
	}
}

func TestLoopLimitOverrides(t *testing.T) {
	resetConfig(t)
	dir := t.TempDir()
	path := filepath.Join(dir, "index.tw")
	writeTemplate(t, path, "@each(i in [1,2]){{ i }}@end")
	Configure(&config.Config{TemplateDir: dir, MaxLoopIterations: 1})

	if _, failure := EvaluateFile(path, nil); failure == nil {
		t.Fatal("expected EvaluateFile to use the configured limit")
	}

	for _, limit := range []int{0, -1, 2} {
		tpl, failure := NewTemplate(&config.Config{MaxLoopIterations: limit})
		if failure != nil {
			t.Fatal(failure)
		}

		got, failure := tpl.String("index", nil)
		if limit == 0 {
			if failure == nil ||
				failure.Message() != fmt.Sprintf(fail.ErrMaxLoopIterations, "@each", 1) {
				t.Fatalf("expected inherited limit, got %q, error %v", got, failure)
			}
		} else if failure != nil || got != "12" {
			t.Fatalf("limit %d: expected 12, got %q, error %v", limit, got, failure)
		}
	}
}
