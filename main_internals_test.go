package main

import (
	"io"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	. "github.com/onsi/gomega"
	"github.com/sclevine/spec"
	"github.com/sclevine/spec/report"
)

func TestRun(t *testing.T) {
	log.SetOutput(io.Discard)
	spec.Run(t, "Run", testRun, spec.Report(report.Terminal{}))
}

func testRun(t *testing.T, when spec.G, it spec.S) {
	g := NewWithT(t)

	// generate runs counterfeiter with args in a new module holding source as
	// package widgets, and returns how many times it loaded packages.
	generate := func(source string, args ...string) int {
		if runtime.GOOS == "windows" {
			t.Skip("counts package loads with a shell script standing in for go")
		}
		goBin, err := exec.LookPath("go")
		g.Expect(err).NotTo(HaveOccurred())

		// A go on PATH that logs each command before running the real one, so
		// the package loads (go list -export) can be counted.
		bin := t.TempDir()
		calls := filepath.Join(bin, "calls")
		script := "#!/bin/sh\necho \"$*\" >> " + calls + "\nexec " + goBin + " \"$@\"\n"
		g.Expect(os.WriteFile(filepath.Join(bin, "go"), []byte(script), 0o755)).To(Succeed())
		t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))

		mod := filepath.Join(t.TempDir(), "widgets")
		g.Expect(os.Mkdir(mod, 0o755)).To(Succeed())
		g.Expect(os.WriteFile(filepath.Join(mod, "go.mod"), []byte("module example.com/widgets\n\ngo 1.22\n"), 0o644)).To(Succeed())
		g.Expect(os.WriteFile(filepath.Join(mod, "widgets.go"), []byte(source), 0o644)).To(Succeed())
		t.Chdir(mod)
		osArgs := os.Args
		defer func() { os.Args = osArgs }()
		os.Args = append([]string{"counterfeiter"}, args...)

		g.Expect(run()).To(Succeed())

		b, err := os.ReadFile(calls)
		g.Expect(err).NotTo(HaveOccurred())
		return strings.Count(string(b), "-export=true")
	}

	it("loads a package once when every directive targets it", func() {
		source := "package widgets\n\nimport \"io\"\n\n" +
			"//counterfeiter:generate . Reader\ntype Reader interface{ Read() io.Reader }\n\n" +
			"//counterfeiter:generate . Writer\ntype Writer interface{ Write() io.Writer }\n\n" +
			"//counterfeiter:generate . Closer\ntype Closer interface{ Close() io.Closer }\n"
		g.Expect(generate(source, "-generate")).To(Equal(1))
		for _, name := range []string{"reader", "writer", "closer"} {
			g.Expect(filepath.Join("widgetsfakes", "fake_"+name+".go")).To(BeAnExistingFile())
		}
	})

	it("loads a package with type errors once for a single fake", func() {
		source := "package widgets\n\ntype Reader interface{ Read() int }\n\nvar broken int = \"not an int\"\n"
		g.Expect(generate(source, ".", "Reader")).To(Equal(1))
		g.Expect(filepath.Join("widgetsfakes", "fake_reader.go")).To(BeAnExistingFile())
	})
}
