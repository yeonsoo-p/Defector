package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintf(os.Stderr, "usage: go run ./tools/build <gen|test|web|build|build-linux|check-crlf>\n")
		os.Exit(2)
	}

	target := os.Args[1]
	var err error
	switch target {
	case "gen":
		err = runGen()
	case "test":
		err = runCmd("", nil, "go", "test", "-race", "./...")
	case "web":
		err = runWeb()
	case "build":
		err = runBuild(runtime.GOOS, runtime.GOARCH, "")
	case "build-linux":
		err = runBuild("linux", "amd64", filepath.Join("dist", "defector-linux-amd64"))
	case "check-crlf":
		err = checkCRLF()
	default:
		err = fmt.Errorf("unknown target %q", target)
	}

	if err != nil {
		fmt.Fprintf(os.Stderr, "build %s failed: %v\n", target, err)
		os.Exit(1)
	}
}

const (
	oapiCodegenPkg = "github.com/oapi-codegen/oapi-codegen/v2/cmd/oapi-codegen@v2.9.0"
	sqlcPkg        = "github.com/sqlc-dev/sqlc/cmd/sqlc@v1.31.1"
)

func runGen() error {
	if err := os.MkdirAll(filepath.Join("internal", "gen", "openapi"), 0o755); err != nil {
		return err
	}
	if err := runGoTool("oapi-codegen", oapiCodegenPkg,
		"-config", filepath.Join("api", "openapi", "oapi-codegen.yaml"),
		filepath.Join("api", "openapi", "openapi.yaml")); err != nil {
		return err
	}
	if err := runGoTool("sqlc", sqlcPkg, "generate"); err != nil {
		return err
	}
	return runNodePkg("web", "run", "gen:api")
}

func runWeb() error {
	if err := runNodePkg("web", "run", "typecheck"); err != nil {
		return err
	}
	return runNodePkg("web", "run", "build")
}

func runBuild(goos, goarch, outPath string) error {
	if err := runWeb(); err != nil {
		return err
	}
	if outPath == "" {
		outPath = filepath.Join("dist", "defector")
		if goos == "windows" {
			outPath += ".exe"
		}
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return err
	}
	ver := envOr("DEFECTOR_VERSION", "dev")
	commit := envOr("DEFECTOR_COMMIT", "local")
	ldflags := fmt.Sprintf("-s -w -buildid= -X main.version=%s -X main.commit=%s", ver, commit)
	env := []string{
		"CGO_ENABLED=0",
		"GOOS=" + goos,
		"GOARCH=" + goarch,
	}
	return runCmd("", env, "go", "build", "-tags", "embedui", "-trimpath", "-ldflags", ldflags, "-o", outPath, "./cmd/defector")
}

func checkCRLF() error {
	var bad []string
	skipDirs := map[string]bool{".git": true, "node_modules": true, "dist": true}
	err := filepath.WalkDir(".", func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if skipDirs[d.Name()] {
				return filepath.SkipDir
			}
			return nil
		}
		ext := strings.ToLower(filepath.Ext(d.Name()))
		switch ext {
		case ".go", ".sql", ".yaml", ".yml", ".json", ".md", ".ts", ".tsx", ".css", ".html", ".sh":
		default:
			if d.Name() != "Dockerfile" && d.Name() != "Caddyfile" && d.Name() != "nginx.conf" {
				return nil
			}
		}
		data, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		if strings.Contains(string(data), "\r\n") {
			bad = append(bad, p)
		}
		return nil
	})
	if err != nil {
		return err
	}
	if len(bad) > 0 {
		return fmt.Errorf("CRLF line endings found in: %s", strings.Join(bad, ", "))
	}
	fmt.Println("CRLF check passed")
	return nil
}

func runGoTool(bin, pkg string, args ...string) error {
	if _, err := exec.LookPath(bin); err == nil {
		return runCmd("", nil, bin, args...)
	}
	full := append([]string{"run", pkg}, args...)
	return runCmd("", nil, "go", full...)
}

func runNodePkg(dir string, args ...string) error {
	if _, err := exec.LookPath("pnpm"); err == nil {
		return runCmd(dir, nil, "pnpm", args...)
	}
	return runCmd(dir, nil, "npm", args...)
}

func runCmd(dir string, extraEnv []string, name string, args ...string) error {
	fmt.Printf("+ %s %s\n", name, strings.Join(args, " "))
	cmd := exec.Command(name, args...)
	cmd.Dir = dir
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if len(extraEnv) > 0 {
		cmd.Env = append(os.Environ(), extraEnv...)
	}
	return cmd.Run()
}

func envOr(k, fallback string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return fallback
}
