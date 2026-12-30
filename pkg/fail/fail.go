package fail

import (
	"errors"
	"fmt"
	"log"

	"github.com/textwire/textwire/v6/pkg/position"
)

// Each string constant here is also an ErrorID on Error object.
// It helps to identify error by checking if ErrorID == fail.ErrEmptyBraces.
const (
	// Parser errors
	ErrEmptyBraces            = "empty expression {{}} - must contain valid code like {{ variable }} or {{ 1 + 2 }}"
	ErrMissingClosingBraces   = "missing closing '%s'"
	ErrMissingEnd             = "missing @end for %s started on line %d"
	ErrWrongPeekToken         = "syntax error: expected '%s' but found '%s'"
	ErrExpectExprAfter        = "expected expression after '%s'"
	ErrCouldNotParseAs        = "cannot parse '%s' as '%s'"
	ErrIllegalToken           = "illegal token '%s'"
	ErrUnclosedString         = "unterminated string literal, missing closing '%s' for string opened on line %d"
	ErrElseifCannotFollowElse = "@elseif cannot come after @else"
	ErrExpectedObjLit         = "expected object literal, got '%s'"
	ErrInvalidObjKey          = "object key must be an identifier or a string, got '%s'"
	ErrLoopControlOutsideLoop = "%s can only be used inside a loop"
	ErrSlotNotDefined         = "@component('%s') references @slot('%s') which doesn't exist in the component file"
	ErrDuplicateReserves      = "found duplicate @reserve('%s') inside of a layout file '%s'"
	ErrDuplicateSlots         = "found duplicate @slot('%s') inside of a component file '%s'"
	ErrDuplicatePass          = "@pass('%s') used '%d' times in @component('%s')"
	ErrDuplicateInserts       = "duplicate @insert('%s') found"
	ErrUnusedInsertDetected   = "@insert('%s') needs to have a matching @reserve('%s') in layout file"
	ErrOnlyOneUseDir          = "@use() directive can only be used once per template"
	ErrForLoopExpectStmt      = "@for() expects statement as post conditional, got expression '%s', like 'i++', 'i = i + 2', etc"
	ErrForLoopExpectInitStmt  = "@for() expects statement as init conditional, got expression '%s', like 'i++', 'i = i + 2', etc"
	ErrForLoopExpectRParen    = "@for() expects ')' after post statement"
	ErrWrongTokenType         = "expected type '%s' but '%s' received"
	ErrNameCannotBeEmpty      = "%s name cannot be empty"
	ErrGlobalFuncFewArgs      = "global function %s() must have at least '%d' arguments, got '%d'"
	ErrGlobalFuncLotsOfArgs   = "global function %s() can have maximum '%d' arguments, got '%d'"
	ErrDirTooManyArgs         = "%s() accepts at most %d arguments"

	// Evaluator (interpreter) errors
	ErrUnknownType               = "unsupported type '%T'"
	ErrInsertMustHaveContent     = "@insert('%s') requires either a block (body) or a second argument"
	ErrIndexNotSupported         = "type '%s' does not support indexing"
	ErrUnknownOp                 = "unknown operator '%s%s'"
	ErrCannotUseOperator         = "operator '%s' is not supported for the combination '%s' %s '%s'"
	ErrCannotDecFromFloat        = "cannot decrement from float '%s' due to error: '%s'"
	ErrPrefixOpIsWrong           = "cannot apply prefix '%s' to type '%s'"
	ErrVariableIsUndefined       = "variable '%s' is not defined"
	ErrReservedIdentifiers       = "'loop' and 'global' are reserved variable names"
	ErrIdentTypeMismatch         = "cannot assign identifier '%s' of type '%s' to type '%s'"
	ErrReadOnlyValue             = "cannot modify read-only value"
	ErrNotSupportedAssign        = "left side of an assign statement must be an identifier, index expression, or object key access, got '%s'"
	ErrDivisionByZero            = "division by zero - divisor cannot be zero"
	ErrEachDirWithNonArrArg      = "cannot use @each(item in array) with non-array type '%s' after 'in' keyword"
	ErrArrIndexInt               = "array index must be an integer, got '%s'"
	ErrArrIndexOutOfBound        = "index %d out of bounds for array of length %d"
	ErrObjIndexStr               = "object index must be a string, got '%s'"
	ErrTemplateDirectives        = "@use, @insert, @reserve, @component only allowed in templates"
	ErrInsertRequiresUse         = "@insert('%s') cannot be used without @use()"
	ErrUseDirMissingLayout       = "@use('%s') missing layout file"
	ErrGlobalFuncMissing         = "global function %s() not found"
	ErrGlobalFuncWrongType       = "global function %s() must have type '%s' as argument '%d', got '%s'"
	ErrFormatDateWrongDate       = "global function formatDate() doesn't support date format '%s'"
	ErrFormatDateParseErr        = "cannot parse date '%s' with layout '%s'"
	ErrKeyOnNonObj               = "'%s' type does not support attribute '%s' access"
	ErrIllegalTypeForInc         = "cannot increment '%s', only integer and float are allowed"
	ErrIllegalTypeForDec         = "cannot decrement '%s', only integer and float are allowed"
	ErrUseDirIsNotAllowed        = "@use() not allowed in layout files - causes infinite recursion"
	ErrUseDirIsNotAllowedInComp  = "@use() not allowed in component files - only in templates"
	ErrReserveIsNotAllowedInComp = "@reserve() not allowed in component files - only in layouts"
	ErrCircularReference         = "cannot assign %s to %s: assignment would create a circular reference."
	ErrCircularValue             = "circular reference detected in '%s'"
	ErrMaxLoopIterations         = "%s exceeds MaxLoopIterations (%d) - check the loop or increase the limit"
	ErrMaxComponentDepth         = "@component('%s') exceeds the maximum component nesting depth of %d - check for a component that includes itself, or increase the limit with the MaxComponentDepth config option"

	// Functions
	ErrFuncNotDefined      = "%s.%s() is not defined"
	ErrCustomFuncPanic     = "custom function %s() panicked: %v"
	ErrFuncMissingArg      = "%s.%s(arg) missing required argument"
	ErrFuncFirstArgInt     = "argument 1 on %s.%s() must be 'integer'"
	ErrFuncFirstArgStr     = "argument 1 on %s.%s() must be 'string'"
	ErrFuncSecondArgInt    = "argument 2 on %s.%s() must be 'integer'"
	ErrFuncSecondArgStr    = "argument 2 on %s.%s() must be 'string'"
	ErrFuncMaxArgs         = "%s.%s() takes at most %d arguments"
	ErrFuncResultTooLarge  = "%s.%s() result is too large, maximum is %d bytes"
	ErrFuncOutOfInt64Range = "%s.%s() result is out of int64 range"
	ErrFuncTruncateArg     = "truncate() only excepts a non-negative integer as its first argument"

	// Template errors
	ErrUnsupportedType      = "unsupported value type '%s'"
	ErrUnsupportedFieldType = "unsupported value type '%s' for field '%s'"
	ErrUintOverflow         = "unsigned integer '%d' is out of int64 range"
	ErrUintOverflowField    = "unsigned integer '%d' for field '%s' is out of int64 range"
	ErrFloat32Conversion    = "cannot convert float32 value: %s"
	ErrTemplateNotFound     = "template file '%s' not found"
	ErrFuncAlreadyDefined   = "custom function '%s' already defined for type '%s'"

	// Linker errors
	ErrDefaultSlotNotDefined = "you are passing default content in your @component('%s'), but default @slot is not defined in component file '%s'"
	ErrUndefinedComponent    = "@component('%s') missing required component file"
)

const (
	OriginPars ErrOrigin = "parser"
	OriginEval ErrOrigin = "evaluator"
	OriginTpl  ErrOrigin = "template"
	OriginLink ErrOrigin = "linker"
)

type ErrOrigin string

// Error is the main error type for Textwire that contains all the necessary
// information about the error like the line number, file path, etc.
type Error struct {
	pos      *position.Pos
	origin   ErrOrigin
	filepath string
	message  string
}

// New creates a new Error instance of Error
func New(pos *position.Pos, filepath string, origin ErrOrigin, msg string, args ...any) *Error {
	if pos == nil {
		pos = &position.Pos{}
	}

	return &Error{
		pos:      pos,
		origin:   origin,
		filepath: filepath,
		message:  fmt.Sprintf(msg, args...),
	}
}

func (e *Error) Filepath() string {
	return e.filepath
}

func (e *Error) Origin() ErrOrigin {
	return e.origin
}

func (e *Error) Pos() *position.Pos {
	return e.pos
}

func (e *Error) Message() string {
	return e.message
}

// Meta returns the error meta information like the file path and line number
func (e *Error) Meta() string {
	var path string
	if e.filepath != "" {
		path = fmt.Sprintf(" in %s", e.filepath)
	}
	return fmt.Sprintf("Textwire ERROR%s:%d", path, e.pos.Line())
}

// String returns the full error message with all the details
func (e *Error) String() string {
	return fmt.Sprintf("[%s]: %s", e.Meta(), e.Message())
}

// FatalOnError calls log.Fatal if the error message is not empty
func (e *Error) FatalOnError() {
	if e == nil {
		return
	}

	log.Fatal(e.String())
}

// PanicOnError panics if the error message is not empty
func (e *Error) PanicOnError() {
	if e == nil {
		return
	}

	panic(e.String())
}

// PrintOnError prints the error message to the standard output
// when the error message is not empty
func (e *Error) PrintOnError() {
	if e == nil {
		return
	}

	log.Println(e.String())
}

func (e *Error) Error() error {
	return errors.New(e.String())
}

func FromError(err error, pos *position.Pos, absPath string, origin ErrOrigin, args ...any) *Error {
	if err == nil {
		panic("err should never be nil in fail.FromError() function")
	}

	if pos == nil {
		pos = &position.Pos{}
	}

	return New(pos, absPath, origin, "%s", err.Error())
}
