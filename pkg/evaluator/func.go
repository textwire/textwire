package evaluator

import (
	"github.com/textwire/textwire/v6/pkg/value"
)

// functions maps a value type to the built-in functions it supports. MaxArgs
// is how many arguments the function takes, not counting the receiver, and a
// negative value means the function takes any number of arguments.
var functions = map[value.ValueType]map[string]*value.Builtin{
	value.STR_VAL: {
		"len":        {Fn: strLenFunc, MaxArgs: 0},
		"split":      {Fn: strSplitFunc, MaxArgs: 1},
		"trim":       {Fn: strTrimFunc, MaxArgs: 1},
		"trimRight":  {Fn: strTrimRightFunc, MaxArgs: 1},
		"trimLeft":   {Fn: strTrimLeftFunc, MaxArgs: 1},
		"upper":      {Fn: strUpperFunc, MaxArgs: 0},
		"lower":      {Fn: strLowerFunc, MaxArgs: 0},
		"capitalize": {Fn: strCapitalizeFunc, MaxArgs: 0},
		"reverse":    {Fn: strReverseFunc, MaxArgs: 0},
		"contains":   {Fn: strContainsFunc, MaxArgs: 1},
		"truncate":   {Fn: strTruncateFunc, MaxArgs: 2},
		"decimal":    {Fn: strDecimalFunc, MaxArgs: 2},
		"at":         {Fn: strAtFunc, MaxArgs: 1},
		"first":      {Fn: strFirstFunc, MaxArgs: 0},
		"last":       {Fn: strLastFunc, MaxArgs: 0},
		"repeat":     {Fn: strRepeatFunc, MaxArgs: 1},
		"format":     {Fn: strFormatFunc, MaxArgs: -1},
	},
	value.ARR_VAL: {
		"len":      {Fn: arrLenFunc, MaxArgs: 0},
		"join":     {Fn: arrJoinFunc, MaxArgs: 1},
		"rand":     {Fn: arrRandFunc, MaxArgs: 0},
		"reverse":  {Fn: arrReverseFunc, MaxArgs: 0},
		"slice":    {Fn: arrSliceFunc, MaxArgs: 2},
		"shuffle":  {Fn: arrShuffleFunc, MaxArgs: 0},
		"contains": {Fn: arrContainsFunc, MaxArgs: 1},
		"append":   {Fn: arrAppendFunc, MaxArgs: -1},
		"prepend":  {Fn: arrPrependFunc, MaxArgs: -1},
		"json":     {Fn: jsonFunc, MaxArgs: 0},
	},
	value.FLOAT_VAL: {
		"int":   {Fn: floatIntFunc, MaxArgs: 0},
		"str":   {Fn: floatStrFunc, MaxArgs: 0},
		"abs":   {Fn: floatAbsFunc, MaxArgs: 0},
		"ceil":  {Fn: floatCeilFunc, MaxArgs: 0},
		"floor": {Fn: floatFloorFunc, MaxArgs: 0},
		"round": {Fn: floatRoundFunc, MaxArgs: 0},
	},
	value.INT_VAL: {
		"float":   {Fn: intFloatFunc, MaxArgs: 0},
		"abs":     {Fn: intAbsFunc, MaxArgs: 0},
		"str":     {Fn: intStrFunc, MaxArgs: 0},
		"len":     {Fn: intLenFunc, MaxArgs: 0},
		"decimal": {Fn: intDecimalFunc, MaxArgs: 2},
	},
	value.BOOL_VAL: {
		"binary": {Fn: boolBinaryFunc, MaxArgs: 0},
		"then":   {Fn: boolThenFunc, MaxArgs: 2},
	},
	value.OBJ_VAL: {
		"json":  {Fn: jsonFunc, MaxArgs: 0},
		"camel": {Fn: objCamelFunc, MaxArgs: 0},
		"get":   {Fn: objGetFunc, MaxArgs: 1},
	},
}

// jsonFunc convert value to json representation
func jsonFunc(receiver value.Literal, _ ...value.Literal) (value.Literal, error) {
	json, err := receiver.JSON()
	if err != nil {
		return nil, err
	}
	return &value.Str{Val: json}, nil
}
