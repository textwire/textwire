package value

type BuiltinFunc func(receiver Literal, args ...Literal) (Literal, error)

type Builtin struct {
	Fn BuiltinFunc
	// MaxArgs is the number of arguments the function accepts, not counting
	// the receiver. A negative value means the function accepts any number
	// of arguments.
	MaxArgs int
}

func (*Builtin) Type() ValueType {
	return BUILTIN_VAL
}

func (*Builtin) String() string {
	return ""
}
