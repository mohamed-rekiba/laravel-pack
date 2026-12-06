package main

import (
	"errors"
	"strings"
	"testing"
)

func TestUseRuntime(t *testing.T) {
	for _, tt := range []struct {
		name, src string
		want      []string
		dontWant  []string
	}{
		{
			name:     "the new app",
			src:      mainSource,
			want:     []string{`pack "github.com/mohamed-rekiba/laravel-pack"`, "pack.Run(bootstrap.Options())"},
			dontWant: []string{"go.laravel.com", "laravel.Run"},
		},
		{
			name: "another use of the framework",
			src: `package main

import laravel "go.laravel.com"

// main starts the app.
func main() {
	options := laravel.Options{}
	laravel.Run(options) // run it
}
`,
			want:     []string{`laravel "go.laravel.com"`, `pack "github.com/mohamed-rekiba/laravel-pack"`, "pack.Run(options) // run it", "// main starts the app."},
			dontWant: []string{"laravel.Run"},
		},
		{
			name: "an alias",
			src: `package main

import (
	lv "go.laravel.com"
)

func main() { lv.Run(lv.Options{}) }
`,
			want: []string{"pack.Run(lv.Options{})", `lv "go.laravel.com"`},
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			out, err := useRuntime([]byte(tt.src))
			if err != nil {
				t.Fatal(err)
			}
			for _, want := range tt.want {
				if !strings.Contains(string(out), want) {
					t.Errorf("main.go = %s, want %s", out, want)
				}
			}
			for _, dontWant := range tt.dontWant {
				if strings.Contains(string(out), dontWant) {
					t.Errorf("main.go = %s, want no %s", out, dontWant)
				}
			}
		})
	}
}

func TestUseRuntimeTwiceChangesNothing(t *testing.T) {
	out, err := useRuntime([]byte(mainSource))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := useRuntime(out); !errors.Is(err, errRunsPack) {
		t.Errorf("err = %v, want errRunsPack", err)
	}
}

func TestUseRuntimeRefusesWhatItCannotChange(t *testing.T) {
	for name, src := range map[string]string{
		"no call":          "package main\n\nimport laravel \"go.laravel.com\"\n\nvar _ = laravel.Options{}\n\nfunc main() {}\n",
		"two calls":        "package main\n\nimport laravel \"go.laravel.com\"\n\nfunc main() {\n\tlaravel.Run(laravel.Options{})\n\tlaravel.Run(laravel.Options{})\n}\n",
		"no import":        "package main\n\nfunc main() {}\n",
		"not package main": "package app\n",
	} {
		if _, err := useRuntime([]byte(src)); err == nil || errors.Is(err, errRunsPack) {
			t.Errorf("%s: err = %v, want an error", name, err)
		}
	}
}

func TestReplaceOldModule(t *testing.T) {
	for _, tt := range []struct {
		name, src, want string
		replaced        bool
	}{
		{
			name:     "the runtime library",
			src:      "package main\n\nimport pack \"github.com/mohamed-rekiba/laravel-pack-go\"\n",
			want:     "package main\n\nimport pack \"github.com/mohamed-rekiba/laravel-pack\"\n",
			replaced: true,
		},
		{
			name:     "a package of the old module",
			src:      "package main\n\nimport (\n\t\"fmt\"\n\t\"github.com/mohamed-rekiba/laravel-pack-go/desktop\"\n)\n",
			want:     "package main\n\nimport (\n\t\"fmt\"\n\t\"github.com/mohamed-rekiba/laravel-pack/desktop\"\n)\n",
			replaced: true,
		},
		{
			name: "a module whose path only starts the same",
			src:  "package main\n\nimport \"github.com/mohamed-rekiba/laravel-pack-gox\"\n",
			want: "package main\n\nimport \"github.com/mohamed-rekiba/laravel-pack-gox\"\n",
		},
	} {
		got, replaced, err := replaceOldModule([]byte(tt.src))
		if err != nil {
			t.Fatalf("%s: %v", tt.name, err)
		}
		if string(got) != tt.want || replaced != tt.replaced {
			t.Errorf("%s: got %q, %v, want %q, %v", tt.name, got, replaced, tt.want, tt.replaced)
		}
	}
}
