package config

import (
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"time"
)

// DefaultMaxComponentDepth is the default value of Config.MaxComponentDepth.
const DefaultMaxComponentDepth = 500

// Config holds the configuration settings for Textwire template engine.
type Config struct {
	// TemplateDir specifies the directory containing Textwire template files.
	// Note: If TemplatesFS is provided, TemplateDir is ignored because there
	// are no absolute paths for embedded files.
	// Default: "templates"
	TemplateDir string

	// TemplateFS provides an optional fs.FS filesystem for template access.
	// Use this field to embed templates into your binary using Go's embed
	// package. When provided, TemplateDir is not used for file access.
	// Default: os.DirFS(TemplateDir)
	TemplateFS fs.FS

	// TemplateExt defines the file extension for Textwire template files.
	// Note: Using a different extension may disable syntax highlighting
	// in editors like VSCode when using the Textwire extension.
	// Default: ".tw"
	TemplateExt string

	// ErrorPagePath sets the relative path to a custom error page template.
	// The path is relative to the template directory
	// (TemplateDir or TemplatesFS root).
	// Default: embed/default-error-page.tw (default error page)
	ErrorPagePath string

	// DebugMode enables detailed error reporting in the browser and server
	// logs. When true, error messages with file paths and line numbers are
	// displayed during development.
	// Default: false
	DebugMode bool

	// GlobalData stores shared data accessible across all templates.
	// Access these values in templates using the `global` object
	// (e.g., `global.authUser`). Useful for storing environment variables,
	// configuration, or common data.
	GlobalData map[string]any

	// FileWatcher watches all of your template files for changes and
	// automatically re-parses them when they are modified. This is intended
	// for development use only and should not be enabled in production due to
	// performance implications. It doesn't work with TemplateFS configuration
	// enabled! Disable it to use file refresh functionality.
	// Default: false
	FileWatcher bool

	// WatcherInterval specifies how often Textwire checks for changes in
	// template files when FileWatcher is enabled. The higher the interval,
	// the less frequently Textwire checks for file changes, which can reduce
	// CPU usage but may delay updates. Values less than 1 second will be
	// treated as the default (1 second). Adjust this value based on your
	// development needs.
	// Default: time.Second (1 second)
	WatcherInterval time.Duration

	// MaxComponentDepth limits how many @component directives can be
	// rendering inside each other at the same time during one render. It
	// stops a component that includes itself, directly or through other
	// components, with an error instead of crashing the program with a stack
	// overflow. Only nesting counts: components rendered one after another,
	// like inside of a loop, don't add up. Values less than 1 are treated as
	// the default.
	// Default: 500
	MaxComponentDepth int

	// MaxLoopIterations limits each @for and @each invocation separately.
	// Nested loops get their own limit each time they run. Only iterations
	// that enter the loop body count. Zero inherits the app-wide setting
	// (unlimited by default), and a negative value disables the limit.
	MaxLoopIterations int

	// usesFS is a flag to determine if user uses TemplateFS or not.
	usesFS bool
}

func New() *Config {
	return &Config{
		TemplateDir:       "templates",
		TemplateExt:       ".tw",
		ErrorPagePath:     "",
		DebugMode:         false,
		GlobalData:        map[string]any{},
		WatcherInterval:   time.Second,
		MaxComponentDepth: DefaultMaxComponentDepth,
	}
}

// UsesFS returns value of usesFS field since that field is private.
func (c *Config) UsesFS() bool {
	return c.usesFS
}

// Clone returns a copy of the config that can be changed without affecting c.
// Mutable containers are copied, so the clone doesn't share them with c.
// When you add a mutable field to Config, copy it here.
// TestClone_CopiesMutableContainers fails until you do.
func (c *Config) Clone() *Config {
	clone := *c
	clone.GlobalData = maps.Clone(c.GlobalData)
	return &clone
}

func (c *Config) Configure(opt *Config) {
	if opt == nil {
		c.ensureTemplateFS()
		return
	}

	if opt.TemplateDir != "" {
		c.TemplateDir = filepath.Clean(opt.TemplateDir)
	}

	if opt.TemplateExt != "" {
		c.TemplateExt = opt.TemplateExt
	}

	if opt.TemplateFS == nil {
		c.TemplateFS = os.DirFS(c.TemplateDir)
	} else {
		c.TemplateFS = opt.TemplateFS
	}

	if opt.ErrorPagePath != "" {
		c.ErrorPagePath = opt.ErrorPagePath
	}

	if opt.WatcherInterval >= time.Second {
		c.WatcherInterval = opt.WatcherInterval
	}

	if opt.GlobalData != nil {
		c.GlobalData = maps.Clone(opt.GlobalData)
	}

	if opt.MaxComponentDepth > 0 {
		c.MaxComponentDepth = opt.MaxComponentDepth
	}

	if opt.MaxLoopIterations != 0 {
		c.MaxLoopIterations = opt.MaxLoopIterations
	}

	c.FileWatcher = opt.FileWatcher
	c.DebugMode = opt.DebugMode
	c.usesFS = opt.TemplateFS != nil
}

// ensureTemplateFS derives a TemplateFS from TemplateDir only when
// there is no TemplateFS to preserve.
func (c *Config) ensureTemplateFS() {
	if c.TemplateFS == nil {
		c.TemplateFS = os.DirFS(c.TemplateDir)
		c.usesFS = false
	}
}
