package textwire

import (
	"sync"

	"github.com/textwire/textwire/v6/config"
	"github.com/textwire/textwire/v6/pkg/evaluator"
	"github.com/textwire/textwire/v6/pkg/fail"
	"github.com/textwire/textwire/v6/pkg/file"
	"github.com/textwire/textwire/v6/pkg/value"
)

var (
	confMu     sync.RWMutex
	userConf   = config.New()
	customFunc = config.NewFunc()
)

// EvaluateString evaluates a given inp string containing Textwire code.
// The function accepts a string template and data to inject into Textwire.
// After evaluation, it returns the processed string and any error encountered.
func EvaluateString(inp string, data map[string]any) (string, *fail.Error) {
	// Standalone renders only need the limit. Avoid cloning all GlobalData.
	confMu.RLock()
	limit := userConf.MaxLoopIterations
	confMu.RUnlock()
	return evaluateString(inp, data, limit)
}

func evaluateString(inp string, data map[string]any, limit int) (string, *fail.Error) {
	prog, errs := parseStr(inp)
	if len(errs) != 0 {
		return "", errs[0]
	}

	scope, err := value.NewScopeFromMap(data, nil)
	if err != nil {
		return "", err
	}

	e := evaluator.NewStandalone(customFunc, limit)
	ctx := evaluator.NewContext(scope, prog.AbsPath)
	evaluated := e.Eval(prog, ctx)
	if evaluated.Is(value.ERR_VAL) {
		return "", evaluated.(*value.Error).Err
	}

	return evaluated.String(), nil
}

// EvaluateFile evaluates a file containing Textwire code.
//
// The absPath an absolute path to the Textwire file.
// The data is a map of variables you want to inject into the Textwire.
func EvaluateFile(absPath string, data map[string]any) (string, *fail.Error) {
	conf := defaultConfig()
	f := file.New("", "", absPath, conf)
	content, err := f.Content()
	if err != nil {
		return "", fail.FromError(err, nil, absPath, fail.OriginTpl)
	}

	res, failure := evaluateString(content, data, conf.MaxLoopIterations)
	if failure != nil {
		return "", failure
	}

	return res, nil
}

// RegisterStrFunc registers a custom function with the given name for the
// string type. You'll be able to use it in your Textwire files.
// e.g. `{{ "Sydney".myFunc() }}`
func RegisterStrFunc(name string, fn config.StrCustomFunc) *fail.Error {
	if _, ok := customFunc.Str[name]; ok {
		return fail.New(nil, "", fail.OriginTpl, fail.ErrFuncAlreadyDefined, name, "strings")
	}

	customFunc.Str[name] = fn

	return nil
}

// RegisterArrFunc registers a custom function with the given name for the
// array type. You'll be able to use it in your Textwire files.
// e.g. `{{ [1, 2].myFunc() }}`
func RegisterArrFunc(name string, fn config.ArrCustomFunc) *fail.Error {
	if _, ok := customFunc.Arr[name]; ok {
		return fail.New(nil, "", fail.OriginTpl, fail.ErrFuncAlreadyDefined, name, "arrays")
	}

	customFunc.Arr[name] = fn

	return nil
}

// RegisterObjFunc registers a custom function with the given name for the
// object type. You'll be able to use it in your Textwire files.
// e.g. `{{ {name: 'Sydney'}.myFunc() }}`
func RegisterObjFunc(name string, fn config.ObjCustomFunc) *fail.Error {
	if _, ok := customFunc.Obj[name]; ok {
		return fail.New(nil, "", fail.OriginTpl, fail.ErrFuncAlreadyDefined, name, "objects")
	}

	customFunc.Obj[name] = fn

	return nil
}

// RegisterIntFunc registers a custom function with the given name for the
// integer type. You'll be able to use it in your Textwire files.
// e.g. `{{ 1.myFunc() }}`
func RegisterIntFunc(name string, fn config.IntCustomFunc) *fail.Error {
	if _, ok := customFunc.Int[name]; ok {
		return fail.New(nil, "", fail.OriginTpl, fail.ErrFuncAlreadyDefined, name, "integers")
	}

	customFunc.Int[name] = fn

	return nil
}

// RegisterFloatFunc registers a custom function with the given name for the
// float type. You'll be able to use it in your Textwire files.
// e.g. `{{ 1.12.myFunc() }}`
func RegisterFloatFunc(name string, fn config.FloatCustomFunc) *fail.Error {
	if _, ok := customFunc.Float[name]; ok {
		return fail.New(nil, "", fail.OriginTpl, fail.ErrFuncAlreadyDefined, name, "floats")
	}

	customFunc.Float[name] = fn

	return nil
}

// RegisterBoolFunc registers a custom function with the given name for the
// boolean type. You'll be able to use it in your Textwire files.
// e.g. `{{ true.myFunc() }}`
func RegisterBoolFunc(name string, fn config.BoolCustomFunc) *fail.Error {
	if _, ok := customFunc.Bool[name]; ok {
		return fail.New(nil, "", fail.OriginTpl, fail.ErrFuncAlreadyDefined, name, "booleans")
	}

	customFunc.Bool[name] = fn

	return nil
}

// Configure sets the app-wide defaults used by templates created afterward
// and by EvaluateFile. MaxLoopIterations also applies to EvaluateString.
// Every Template keeps the config it was created with.
func Configure(opt *config.Config) {
	confMu.Lock()
	defer confMu.Unlock()

	userConf.Configure(opt)
}

// defaultConfig returns a snapshot of the app-wide configuration.
func defaultConfig() *config.Config {
	confMu.RLock()
	defer confMu.RUnlock()

	return userConf.Clone()
}
