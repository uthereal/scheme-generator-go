package generator

import "errors"

// ErrNilFS indicates that a nil input filesystem was provided to Run.
var ErrNilFS = errors.New("input filesystem cannot be nil")

// ErrEmptyPackageName indicates that Options.PackageName is empty.
var ErrEmptyPackageName = errors.New("package name cannot be empty")

// ErrEmptyOutputDir indicates that Options.OutputDir is empty.
var ErrEmptyOutputDir = errors.New("output directory cannot be empty")
