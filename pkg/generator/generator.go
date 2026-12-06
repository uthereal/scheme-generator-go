package generator

import (
	"fmt"
	"io/fs"
	"os"

	"github.com/uthereal/scheme-generator-psql-go/internal/emitter"
	internalfs "github.com/uthereal/scheme-generator-psql-go/internal/fs"
	"github.com/uthereal/scheme-generator-psql-go/internal/parser"
)

// Options configures SQL DDL parsing and Go model generation.
type Options struct {
	// PackageName is the Go package name declared in generated files.
	PackageName string
	// OutputDir is the destination directory where generated files are
	// written.
	OutputDir string
}

// Run parses SQL DDL files from fSys and atomically writes generated Go files
// according to opts.
func Run(fSys fs.FS, opts Options) error {
	if fSys == nil {
		return ErrNilFS
	}
	if opts.PackageName == "" {
		return ErrEmptyPackageName
	}
	if opts.OutputDir == "" {
		return ErrEmptyOutputDir
	}

	ddl, err := internalfs.ReadSQLFiles(fSys)
	if err != nil {
		return fmt.Errorf("failed to read SQL files -> %w", err)
	}

	state := parser.NewPostgresAccumulator()
	err = state.ParseDDL(ddl)
	if err != nil {
		return fmt.Errorf("failed to parse DDL -> %w", err)
	}

	tempDir, err := os.MkdirTemp("", "scheme-gen-*")
	if err != nil {
		return fmt.Errorf("failed to create staging directory -> %w", err)
	}
	defer func() {
		_ = os.RemoveAll(tempDir)
	}()

	err = emitter.NewEmitter(tempDir, opts.PackageName).
		EmitSchemas(state.Schemas)
	if err != nil {
		return fmt.Errorf("failed to emit schemas -> %w", err)
	}

	err = os.MkdirAll(opts.OutputDir, 0755)
	if err != nil {
		return fmt.Errorf("failed to create output directory -> %w", err)
	}

	err = internalfs.CopyDir(tempDir, opts.OutputDir)
	if err != nil {
		return fmt.Errorf(
			"failed to copy staged files to output directory -> %w", err,
		)
	}

	return nil
}
