package evaluator

import (
	"time"

	"github.com/textwire/textwire/v6/config"
	"github.com/textwire/textwire/v6/pkg/ast"
	"github.com/textwire/textwire/v6/pkg/fail"
	"github.com/textwire/textwire/v6/pkg/value"
)

var (
	NIL      = &value.Nil{}
	TRUE     = &value.Bool{Val: true}
	FALSE    = &value.Bool{Val: false}
	BREAK    = &value.Break{}
	CONTINUE = &value.Continue{}
)

type Evaluator struct {
	customFunc        *config.Func
	usingTemplates    bool
	maxLoopIterations int

	// config can be nil when Textwire is used for simple string and
	// file evaluation. If config is not nil, it means we use templates.
	config *config.Config

	// compDepth is the number of components that are rendering inside each
	// other right now. It goes up when a component starts rendering and down
	// when it finishes, so sibling components don't add up. A new Evaluator
	// is created for every render, so renders don't share this counter.
	compDepth int

	// global is the frozen global value used by scopes the evaluator creates
	// for layouts and components.
	global *value.Obj
}

// New returns an evaluator. A nil global falls back to the shared empty one.
func New(customFunc *config.Func, conf *config.Config, global *value.Obj) *Evaluator {
	e := &Evaluator{
		customFunc:     customFunc,
		config:         conf,
		usingTemplates: conf != nil,
		global:         global,
	}
	if conf != nil {
		e.maxLoopIterations = conf.MaxLoopIterations
	}
	return e
}

// NewStandalone applies render settings without enabling template-only directives.
func NewStandalone(customFunc *config.Func, limit int) *Evaluator {
	return &Evaluator{customFunc: customFunc, maxLoopIterations: limit}
}

func (e *Evaluator) Eval(node ast.Node, ctx *Context) value.Value {
	if val := e.evalValue(node, ctx); val != nil {
		return val
	}

	if lit := e.evalLiteral(node, ctx); lit != nil {
		return lit
	}

	return e.newError(node, ctx, fail.ErrUnknownType, node)
}

func (e *Evaluator) evalValue(node ast.Node, ctx *Context) value.Value {
	switch node := node.(type) {
	case *ast.Program:
		return e.program(node, ctx)
	case *ast.Embedded:
		return e.embedded(node, ctx)
	case *ast.Block:
		return e.block(node, ctx)
	case *ast.ContinueDir:
		return CONTINUE
	case *ast.BreakDir:
		return BREAK
	case *ast.UseDir:
		return e.useDir(node, ctx)
	case *ast.ReserveDir:
		return e.reserveDir(node, ctx)
	case *ast.BreakifDir:
		return e.breakifDir(node, ctx)
	case *ast.CompDir:
		return e.compDir(node, ctx)
	case *ast.ContinueifDir:
		return e.continueifDir(node, ctx)
	case *ast.SlotDir:
		return e.slotDir(node, ctx)
	case *ast.PassDir:
		return NIL
	case *ast.DumpDir:
		return e.dumpDir(node, ctx)
	case *ast.InsertDir:
		return e.insertDir(node, ctx)
	case *ast.IfDir:
		return e.ifDir(node, ctx)
	case *ast.ForDir:
		return e.forDir(node, ctx)
	case *ast.EachDir:
		return e.eachDir(node, ctx)
	case *ast.Text:
		return &value.Text{Val: node.String()}
	}
	return nil
}

func (e *Evaluator) evalLiteral(node ast.Node, ctx *Context) value.Literal {
	switch node := node.(type) {
	case *ast.AssignStmt:
		return e.assignStmt(node, ctx)
	case *ast.IncStmt:
		return e.incStmt(node, ctx)
	case *ast.DecStmt:
		return e.decStmt(node, ctx)

	// Expressions
	case *ast.IdentExpr:
		return e.identExpr(node, ctx)
	case *ast.IndexExpr:
		return e.indexExpr(node, ctx)
	case *ast.DotExpr:
		return e.dotExpr(node, ctx)
	case *ast.StrExpr:
		return e.strExpr(node)
	case *ast.BoolExpr:
		return nativeBoolToBoolObj(node.Val)
	case *ast.ObjExpr:
		return e.objExpr(node, ctx)
	case *ast.ArrExpr:
		return e.arrExpr(node, ctx)
	case *ast.PrefixExpr:
		return e.prefixExpr(node, ctx)
	case *ast.TernaryExpr:
		return e.ternaryExpr(node, ctx)
	case *ast.InfixExpr:
		return e.infixExpr(node.Op, node.Left, node.Right, ctx)
	case *ast.CallExpr:
		return e.callExpr(node, ctx)
	case *ast.GlobalCallExpr:
		return e.globalCallExpr(node, ctx)
	case *ast.IntExpr:
		return &value.Int{Val: node.Val}
	case *ast.FloatExpr:
		return &value.Float{Val: node.Val}

	case *ast.NilExpr, *ast.Absent, *ast.Illegal:
		return NIL
	}
	return nil
}

func (e *Evaluator) program(prog *ast.Program, ctx *Context) value.Value {
	ctx.useState.dir = prog.UseDir
	ctx.useState.ran = false

	block := value.NewBlock(len(prog.Chunks))

	for i := range prog.Chunks {
		val := e.Eval(prog.Chunks[i], ctx)
		if isError(val) {
			return val
		}
		block.Append(val)
	}

	// A template with @use renders only the layout. The directive has to run
	// for that to happen, so a false condition around @use keeps the regular
	// template output instead.
	// For a template without @use, the condition is false, so program()
	// returns block.
	if !ctx.useState.ran {
		return block
	}

	return e.renderLayout(ctx.useState.dir, ctx)
}

func (e *Evaluator) embedded(embeddedAst *ast.Embedded, ctx *Context) value.Value {
	embedded := value.NewEmbedded(len(embeddedAst.Segments), embeddedAst.IsRaw)

	for _, segment := range embeddedAst.Segments {
		segment := e.evalLiteral(segment, ctx)
		if isError(segment) {
			return segment
		}
		embedded.Segments = append(embedded.Segments, segment)
	}

	return embedded
}

// escapedEmbedded wraps val like {{ val }} does, so it's printed with HTML
// escaping unless it's marked with the raw() function.
func escapedEmbedded(val value.Literal) *value.Embedded {
	embedded := value.NewEmbedded(1, false)
	embedded.Segments = append(embedded.Segments, val)
	return embedded
}

func (e *Evaluator) ifDir(ifDir *ast.IfDir, ctx *Context) value.Value {
	cond := e.evalLiteral(ifDir.Cond, ctx)
	if isError(cond) {
		return cond
	}

	ifCtx := ctx.childContext()
	if isTruthy(cond) {
		return e.Eval(ifDir.IfBlock, ifCtx)
	}

	for i := range ifDir.ElseifDirs {
		elseifNode := ifDir.ElseifDirs[i]

		cond = e.evalLiteral(elseifNode.Cond, ifCtx)
		if isError(cond) {
			return cond
		}

		if isTruthy(cond) {
			return e.Eval(elseifNode.Block, ifCtx)
		}
	}

	if ifDir.ElseBlock != nil {
		return e.Eval(ifDir.ElseBlock, ifCtx)
	}

	return NIL
}

func (e *Evaluator) block(astBlock *ast.Block, ctx *Context) value.Value {
	if astBlock == nil {
		return NIL
	}

	block := value.NewBlock(len(astBlock.Chunks))

	for i := range astBlock.Chunks {
		chunk := e.Eval(astBlock.Chunks[i], ctx)
		if isError(chunk) {
			return chunk
		}

		block.Append(chunk)

		if value.HasBreak(chunk) || value.HasContinue(chunk) {
			break
		}
	}

	return block
}

func (e *Evaluator) assignStmt(assignStmt *ast.AssignStmt, ctx *Context) value.Literal {
	right := e.evalLiteral(assignStmt.Right, ctx)
	if isError(right) {
		return right
	}

	return e.assignTo(assignStmt.Left, assignStmt.Right, right, ctx)
}

func (e *Evaluator) assignTo(
	left ast.Expression,
	rightExpr ast.Expression,
	rightVal value.Literal,
	ctx *Context,
) value.Literal {
	switch l := left.(type) {
	case *ast.IdentExpr:
		return e.assignIdent(l, rightVal, ctx)
	case *ast.IndexExpr:
		return e.assignIndexExp(l, rightExpr, rightVal, ctx)
	case *ast.DotExpr:
		return e.assignDotExp(l, rightExpr, rightVal, ctx)
	}

	return e.newError(
		left,
		ctx,
		fail.ErrNotSupportedAssign,
		assignTargetName(left),
	)
}

// assignTargetName names the type of an expression that cannot be assigned to.
func assignTargetName(expr ast.Expression) string {
	switch expr.(type) {
	case *ast.PrefixExpr:
		return "prefix expression"
	case *ast.InfixExpr:
		return "infix expression"
	}

	if valType := value.FromTokenToValueType(expr.Tok().Type); valType != value.ERR_VAL {
		return string(valType)
	}

	return "expression"
}

func (e *Evaluator) assignIdent(
	ident *ast.IdentExpr,
	rightVal value.Literal,
	ctx *Context,
) value.Literal {
	if err := ctx.scope.Set(ident.Name, rightVal); err != nil {
		return e.newError(ident, ctx, "%s", err.Error())
	}
	return NIL
}

func (e *Evaluator) assignIndexExp(
	indexExpr *ast.IndexExpr,
	rightExpr ast.Expression,
	rightVal value.Literal,
	ctx *Context,
) value.Literal {
	left := e.evalLiteral(indexExpr.Left, ctx)
	if isError(left) {
		return left
	}

	idx := e.evalLiteral(indexExpr.Index, ctx)
	if isError(idx) {
		return idx
	}

	switch l := left.(type) {
	case *value.Arr:
		return e.assignArrIndexExp(l, idx, indexExpr, rightExpr, rightVal, ctx)
	case *value.Obj:
		return e.assignObjIndexExp(l, idx, indexExpr, rightExpr, rightVal, ctx)
	}

	return e.newError(indexExpr, ctx, fail.ErrIndexNotSupported, left.Type())
}

func (e *Evaluator) assignArrIndexExp(
	arr *value.Arr,
	idx value.Literal,
	indexExpr *ast.IndexExpr,
	rightExpr ast.Expression,
	rightVal value.Literal,
	ctx *Context,
) value.Literal {
	if arr.IsFrozen() {
		return e.newError(indexExpr, ctx, fail.ErrReadOnlyValue)
	}

	// Index must be integer
	if !idx.Is(value.INT_VAL) {
		return e.newError(indexExpr, ctx, fail.ErrArrIndexInt, idx.Type())
	}

	index := idx.(*value.Int).Val

	if index < 0 || index >= int64(len(arr.Elements)) {
		return e.newError(indexExpr, ctx, fail.ErrArrIndexOutOfBound, index, len(arr.Elements))
	}

	if value.References(rightVal, arr) {
		return e.circularAssignError(indexExpr, rightExpr, ctx)
	}

	arr.Elements[index] = rightVal

	return NIL
}

func (e *Evaluator) assignObjIndexExp(
	obj *value.Obj,
	idx value.Literal,
	indexExpr *ast.IndexExpr,
	rightExpr ast.Expression,
	rightVal value.Literal,
	ctx *Context,
) value.Literal {
	if obj.IsFrozen() {
		return e.newError(indexExpr, ctx, fail.ErrReadOnlyValue)
	}

	if !idx.Is(value.STR_VAL) {
		return e.newError(indexExpr, ctx, fail.ErrObjIndexStr, idx.Type())
	}

	if value.References(rightVal, obj) {
		return e.circularAssignError(indexExpr, rightExpr, ctx)
	}

	key := resolveObjKey(obj, idx.(*value.Str).Val)
	obj.Pairs[key] = rightVal

	return NIL
}

func (e *Evaluator) assignDotExp(
	dotExp *ast.DotExpr,
	rightExpr ast.Expression,
	rightVal value.Literal,
	ctx *Context,
) value.Literal {
	// Evaluate the left side to get the value
	left := e.evalLiteral(dotExp.Left, ctx)
	if isError(left) {
		return left
	}

	// Get the key (property name)
	key := dotExp.Key.(*ast.IdentExpr).Name

	// Type assert that left is a value
	obj, ok := left.(*value.Obj)
	if !ok {
		return e.newError(dotExp, ctx, fail.ErrKeyOnNonObj, left.Type(), key)
	}

	if obj.IsFrozen() {
		return e.newError(dotExp, ctx, fail.ErrReadOnlyValue)
	}

	if value.References(rightVal, obj) {
		return e.circularAssignError(dotExp, rightExpr, ctx)
	}

	obj.Pairs[resolveObjKey(obj, key)] = rightVal

	return NIL
}

func (e *Evaluator) useDir(useDir *ast.UseDir, ctx *Context) value.Value {
	if useDir.LayoutProg == nil {
		if e.usingTemplates {
			return e.newError(useDir, ctx, fail.ErrUseDirMissingLayout, useDir.Name.Val)
		}
		return e.newError(useDir, ctx, fail.ErrTemplateDirectives)
	}

	// The layout is rendered after all template chunks run, so @insert
	// directives that are evaluated later still reach it.
	ctx.useState.dir = useDir
	ctx.useState.ran = true

	return NIL
}

// renderLayout renders the layout after the template body has run and its
// inserts are collected. Only a layout whose @use directive actually ran is
// rendered, so a false condition around @use keeps the regular output.
func (e *Evaluator) renderLayout(useDir *ast.UseDir, ctx *Context) value.Value {
	layoutCtx := NewContext(value.NewScope(e.global), useDir.LayoutProg.AbsPath)
	layoutCtx.inserts = ctx.inserts

	// Make sure that layout is missing @use
	if useDir.LayoutProg.IsLayout && useDir.LayoutProg.HasUseDir() {
		return e.newError(useDir.LayoutProg.UseDir, layoutCtx, fail.ErrUseDirIsNotAllowed)
	}

	layout := e.Eval(useDir.LayoutProg, layoutCtx)
	if isError(layout) {
		return layout
	}

	return &value.Use{
		Path:   useDir.Name.Val,
		Layout: layout,
	}
}

func (e *Evaluator) reserveDir(reserveDir *ast.ReserveDir, ctx *Context) value.Value {
	if !e.usingTemplates {
		return e.newError(reserveDir, ctx, fail.ErrTemplateDirectives)
	}

	name := reserveDir.Name.Val
	insert, ok := ctx.inserts[name]
	if !ok {
		// Inserts are optional, NIL when not provided or fallback argument
		fallback := e.evalLiteral(reserveDir.Fallback, ctx)
		if isError(fallback) || fallback == NIL {
			return fallback
		}
		return escapedEmbedded(fallback)
	}

	return &value.Reserve{
		Name:   name,
		Insert: insert,
	}
}

func (e *Evaluator) compDir(compDir *ast.CompDir, ctx *Context) value.Value {
	if !e.usingTemplates {
		return e.newError(compDir, ctx, fail.ErrTemplateDirectives)
	}

	name := compDir.Name.Val
	if compDir.CompProg == nil {
		return e.newError(compDir, ctx, fail.ErrUndefinedComponent, name)
	}

	compCtx := NewContext(value.NewScope(e.global), compDir.CompProg.AbsPath)

	if compCtx.slots[name] == nil {
		compCtx.slots[name] = map[string]value.Value{}
	}

	if err := e.evalCompDirPasses(compDir, ctx, compCtx); err != nil {
		return err
	}

	if compDir.Argument != nil {
		err := e.passCompArgsToCtx(compDir, ctx, compCtx)
		if err != nil {
			return err
		}
	}

	maxDepth := e.maxCompDepth()
	if e.compDepth >= maxDepth {
		return e.newError(compDir, ctx, fail.ErrMaxComponentDepth, name, maxDepth)
	}

	e.compDepth++
	defer func() { e.compDepth-- }()

	content := e.Eval(compDir.CompProg, compCtx)
	if isError(content) {
		return content
	}

	return &value.Component{
		Name:    name,
		Content: content,
	}
}

// maxCompDepth returns how many components can render inside each other.
func (e *Evaluator) maxCompDepth() int {
	if e.config == nil || e.config.MaxComponentDepth < 1 {
		return config.DefaultMaxComponentDepth
	}
	return e.config.MaxComponentDepth
}

func (e *Evaluator) evalCompDirPasses(compDir *ast.CompDir, ctx, compCtx *Context) value.Value {
	for _, passDir := range compDir.Passes {
		if passDir.Cond != nil {
			cond := e.evalLiteral(passDir.Cond, ctx)
			if isError(cond) {
				return cond
			}

			if !isTruthy(cond) {
				continue
			}
		}

		passBlock := e.block(passDir.Block, ctx)
		if isError(passBlock) {
			return passBlock
		}

		compCtx.slots[compDir.Name.Val][passDir.Name.Val] = passBlock
	}

	// Save content from default @pass
	if compDir.DefaultPass != nil {
		passBlock := e.block(compDir.DefaultPass.Block, ctx)
		if isError(passBlock) {
			return passBlock
		}
		compCtx.slots[compDir.Name.Val][""] = passBlock
	}

	return nil
}

func (e *Evaluator) passCompArgsToCtx(compDir *ast.CompDir, ctx, compCtx *Context) value.Value {
	for key, arg := range compDir.Argument.Pairs {
		obj := e.evalLiteral(arg, ctx)
		if isError(obj) {
			return obj
		}

		if err := compCtx.scope.Set(key, obj); err != nil {
			return e.newError(compDir, ctx, "%s", err.Error())
		}
	}
	return nil
}

func (e *Evaluator) forDir(forDir *ast.ForDir, ctx *Context) value.Value {
	forCtx := ctx.childContextWithNewScope()

	init := e.forDirInit(forDir.Init, forCtx)
	if isError(init) {
		return init
	}

	// Evaluate ElseBlock block if user's condition is false
	cond := e.evalLiteral(forDir.Cond, forCtx)
	if isError(cond) {
		return cond
	}

	if !isTruthy(cond) && forDir.ElseBlock != nil {
		return e.Eval(forDir.ElseBlock, forCtx)
	}

	blockLen := 0
	if forDir.Block != nil {
		blockLen = len(forDir.Block.Chunks)
	}

	block := value.NewBlock(blockLen)

	hasCond := hasForCond(forDir.Cond)
	limit := e.maxLoopIterations
	parentLoop := nearestLoop(forCtx)
	index := 0

	// Loop through the block until the user's condition is false
	for {
		cond = e.evalLiteral(forDir.Cond, forCtx)
		if isError(cond) {
			return cond
		}

		if hasCond && !isTruthy(cond) {
			break
		}

		if limit > 0 && index >= limit {
			return e.newError(forDir, forCtx, fail.ErrMaxLoopIterations, "@for", limit)
		}

		forCtx.scope.SetLoopVar(loopObj(index, -1, parentLoop))
		index++

		val := e.Eval(forDir.Block, forCtx)
		if isError(val) {
			return val
		}

		broken := value.HasBreak(val)

		block.Append(stripControlDirs(val))

		if broken {
			break
		}

		post := e.evalLiteral(forDir.Post, forCtx)
		if isError(post) {
			return post
		}
	}

	return block
}

// hasForCond reports whether a @for directive has a real condition.
// A missing or empty condition means the loop runs until it breaks.
func hasForCond(cond ast.Expression) bool {
	if cond == nil {
		return false
	}

	_, isEmpty := cond.(*ast.Absent)

	return !isEmpty
}

func (e *Evaluator) forDirInit(init ast.Statement, ctx *Context) value.Literal {
	assign, ok := init.(*ast.AssignStmt)
	if !ok {
		return e.evalLiteral(init, ctx)
	}

	ident, ok := assign.Left.(*ast.IdentExpr)
	if !ok {
		return e.evalLiteral(init, ctx)
	}

	right := e.evalLiteral(assign.Right, ctx)
	if isError(right) {
		return right
	}

	if err := ctx.scope.SetLoopVariable(ident.Name, right); err != nil {
		return e.newError(init, ctx, "%s", err.Error())
	}

	return NIL
}

func (e *Evaluator) eachDir(eachDir *ast.EachDir, ctx *Context) value.Value {
	eachCtx := ctx.childContextWithNewScope()
	varName := eachDir.Var.Name

	arrObj := e.evalLiteral(eachDir.Arr, eachCtx)
	if isError(arrObj) {
		return arrObj
	}

	arr, ok := arrObj.(*value.Arr)
	if !ok {
		return e.newError(eachDir, eachCtx, fail.ErrEachDirWithNonArrArg, arrObj.Type())
	}

	arrElems := arr.Elements

	// Evaluate ElseBlock when array is empty
	if len(arrElems) == 0 && eachDir.ElseBlock != nil {
		return e.Eval(eachDir.ElseBlock, eachCtx)
	}

	limit := e.maxLoopIterations
	size := len(arrElems)
	if limit > 0 {
		size = min(size, limit)
	}
	block := value.NewBlock(size)
	parentLoop := nearestLoop(eachCtx)

	for i := range arrElems {
		if limit > 0 && i >= limit {
			return e.newError(eachDir, eachCtx, fail.ErrMaxLoopIterations, "@each", limit)
		}

		if err := eachCtx.scope.SetLoopVariable(varName, arrElems[i]); err != nil {
			return e.newError(eachDir, eachCtx, "%s", err.Error())
		}

		eachCtx.scope.SetLoopVar(loopObj(i, len(arrElems), parentLoop))

		val := e.Eval(eachDir.Block, eachCtx)
		if isError(val) {
			return val
		}

		broken := value.HasBreak(val)

		block.Append(stripControlDirs(val))
		if broken {
			break
		}
	}

	return block
}

// nearestLoop returns the loop object from the closest active loop.
// It returns nil when the current context is not inside a loop.
func nearestLoop(ctx *Context) value.Literal {
	loop, ok := ctx.scope.Get("loop")
	if !ok {
		return nil
	}
	return loop
}

// loopObj builds the loop metadata for a loop iteration. A negative total
// means the total iteration count is unknown, so the "last" property is
// omitted. The parent field is only added for nested loops, so missing parent
// access follows the normal object-property behavior.
func loopObj(index, total int, parent value.Literal) map[string]value.Literal {
	pairs := map[string]value.Literal{
		"index": &value.Int{Val: int64(index)},
		"first": nativeBoolToBoolObj(index == 0),
		"iter":  &value.Int{Val: int64(index + 1)},
	}

	if total >= 0 {
		pairs["last"] = nativeBoolToBoolObj(index == total-1)
	}

	if parent != nil {
		pairs["parent"] = parent
	}

	return pairs
}

func (e *Evaluator) breakifDir(breakifDir *ast.BreakifDir, ctx *Context) value.Value {
	cond := e.evalLiteral(breakifDir.Cond, ctx)
	if isError(cond) {
		return cond
	}

	if isTruthy(cond) {
		return BREAK
	}

	return NIL
}

func (e *Evaluator) continueifDir(contifDir *ast.ContinueifDir, ctx *Context) value.Value {
	cond := e.evalLiteral(contifDir.Cond, ctx)
	if isError(cond) {
		return cond
	}

	if isTruthy(cond) {
		return CONTINUE
	}

	return NIL
}

func (e *Evaluator) slotDir(slotDir *ast.SlotDir, ctx *Context) value.Value {
	name := slotDir.Name.Val
	compName := slotDir.CompName

	// Get slot's content from the context
	content, ok := ctx.slots[compName][name]
	if !ok {
		// Slots are optional in component files since v3.1.0
		return NIL
	}

	return &value.Slot{Name: name, Content: content}
}

func (e *Evaluator) insertDir(insertDir *ast.InsertDir, ctx *Context) value.Value {
	if !e.usingTemplates {
		return e.newError(insertDir, ctx, fail.ErrTemplateDirectives)
	}

	name := insertDir.Name.Val
	if ctx.useState.dir == nil {
		return e.newError(insertDir, ctx, fail.ErrInsertRequiresUse, name)
	}

	block := e.combineInsertContent(insertDir, ctx)
	if isError(block) {
		return block
	}

	ctx.inserts[name] = block

	return NIL
}

// combineInsertContent combines insert Argument and Block (depending what user has)
// into a single value that we can work with.
func (e *Evaluator) combineInsertContent(insertDir *ast.InsertDir, ctx *Context) value.Value {
	arg := e.evalLiteral(insertDir.Argument, ctx)
	if isError(arg) {
		return arg
	}

	if arg != NIL {
		return escapedEmbedded(arg)
	}

	if insertDir.Block == nil {
		return e.newError(insertDir, ctx, fail.ErrInsertMustHaveContent, insertDir.Name.Val)
	}

	return e.Eval(insertDir.Block, ctx)
}

func (e *Evaluator) dumpDir(dumpDir *ast.DumpDir, ctx *Context) value.Value {
	dump := value.NewDump(len(dumpDir.Args))

	for i := range dumpDir.Args {
		evaluated := e.evalLiteral(dumpDir.Args[i], ctx)
		dump.Vals = append(dump.Vals, evaluated)
	}

	return dump
}

func (e *Evaluator) identExpr(ident *ast.IdentExpr, ctx *Context) value.Literal {
	if val, ok := ctx.scope.Get(ident.Name); ok {
		return val
	}

	return e.newError(ident, ctx, fail.ErrVariableIsUndefined, ident.Name)
}

func (e *Evaluator) indexExpr(indexExp *ast.IndexExpr, ctx *Context) value.Literal {
	left := e.evalLiteral(indexExp.Left, ctx)
	if isError(left) {
		return left
	}

	idx := e.evalLiteral(indexExp.Index, ctx)
	if isError(idx) {
		return idx
	}

	switch {
	case left.Is(value.ARR_VAL) && idx.Is(value.INT_VAL):
		return e.arrIndexExp(left, idx)
	case left.Is(value.OBJ_VAL) && idx.Is(value.STR_VAL):
		return e.objKeyExp(left.(*value.Obj), idx.(*value.Str).Val)
	case left.Is(value.OBJ_VAL):
		return e.newError(indexExp, ctx, fail.ErrObjIndexStr, idx.Type())
	}

	return e.newError(indexExp, ctx, fail.ErrIndexNotSupported, left.Type())
}

func (e *Evaluator) arrIndexExp(arrObj, idx value.Literal) value.Literal {
	arr := arrObj.(*value.Arr)
	index := idx.(*value.Int).Val
	max := int64(len(arr.Elements) - 1)

	if index < 0 || index > max {
		return value.NewNil(value.NilOriginMissingIndex)
	}

	return arr.Elements[index]
}

func (e *Evaluator) objKeyExp(obj *value.Obj, key string) value.Literal {
	if pair, ok := obj.Pairs[key]; ok {
		return pair
	}

	// Capitalize the first letter of the key and try again to support
	// case insensitive key access for the first key character.
	if pair, ok := obj.Pairs[capitalizeFirst(key)]; ok {
		return pair
	}

	return value.NewNil(value.NilOriginMissingProp)
}

// resolveObjKey returns the existing key that reads resolve to, so writes
// update struct fields like Count instead of adding a new count key.
func resolveObjKey(obj *value.Obj, key string) string {
	if _, ok := obj.Pairs[key]; ok {
		return key
	}

	capitalized := capitalizeFirst(key)
	if _, ok := obj.Pairs[capitalized]; ok {
		return capitalized
	}

	return key
}

func (e *Evaluator) dotExpr(dotExp *ast.DotExpr, ctx *Context) value.Literal {
	left := e.evalLiteral(dotExp.Left, ctx)
	if isError(left) {
		return left
	}

	key := dotExp.Key.(*ast.IdentExpr)
	obj, ok := left.(*value.Obj)
	if !ok {
		return e.newError(dotExp, ctx, fail.ErrKeyOnNonObj, left.Type(), key)
	}

	return e.objKeyExp(obj, key.Name)
}

func (e *Evaluator) strExpr(strLit *ast.StrExpr) value.Literal {
	return &value.Str{Val: strLit.Val}
}

func (e *Evaluator) prefixExpr(prefixExp *ast.PrefixExpr, ctx *Context) value.Literal {
	right := e.evalLiteral(prefixExp.Right, ctx)
	if isError(right) {
		return right
	}

	switch prefixExp.Op {
	case "-":
		return e.minusPrefixOpExp(right, prefixExp, ctx)
	case "!":
		return e.bangOpExp(right, prefixExp, ctx)
	}

	return e.newError(prefixExp, ctx, fail.ErrUnknownOp, prefixExp.Op, right.Type())
}

func (e *Evaluator) ternaryExpr(ternExp *ast.TernaryExpr, ctx *Context) value.Literal {
	cond := e.evalLiteral(ternExp.Cond, ctx)
	if isError(cond) {
		return cond
	}

	if isTruthy(cond) {
		return e.evalLiteral(ternExp.IfExpr, ctx)
	}

	return e.evalLiteral(ternExp.ElseExpr, ctx)
}

func (e *Evaluator) arrExpr(arrLit *ast.ArrExpr, ctx *Context) value.Literal {
	elems := e.evalExpressions(arrLit.Elements, ctx)
	if len(elems) == 1 && isError(elems[0]) {
		return elems[0]
	}

	return &value.Arr{Elements: elems}
}

func (e *Evaluator) objExpr(objLit *ast.ObjExpr, ctx *Context) value.Literal {
	pairs := make(map[string]value.Literal, len(objLit.Pairs))

	for key, val := range objLit.Pairs {
		valObj := e.evalLiteral(val, ctx)
		if isError(valObj) {
			return valObj
		}

		pairs[key] = valObj
	}

	return value.NewObj(pairs)
}

func (e *Evaluator) evalExpressions(exps []ast.Expression, ctx *Context) []value.Literal {
	evaluatedObjs := make([]value.Literal, 0, len(exps))

	for i := range exps {
		evaluated := e.evalLiteral(exps[i], ctx)
		if isError(evaluated) {
			return []value.Literal{evaluated}
		}

		evaluatedObjs = append(evaluatedObjs, evaluated)
	}

	return evaluatedObjs
}

func (e *Evaluator) infixExpr(
	op string,
	leftNode,
	rightNode ast.Expression,
	ctx *Context,
) value.Literal {
	left := e.evalLiteral(leftNode, ctx)
	if isError(left) {
		return left
	}

	if obj, ok := e.shortCircuit(left, op); ok {
		return obj
	}

	right := e.evalLiteral(rightNode, ctx)
	if isError(right) {
		return right
	}

	if op == "&&" || op == "||" {
		return e.logicalExp(op, right, left, leftNode, ctx)
	}

	return e.operatorExp(op, left, right, leftNode, ctx)
}

// Short-circuit evaluation for logical operators to prevent
// checking conditions if the left side is false.
func (e *Evaluator) shortCircuit(left value.Literal, op string) (value.Literal, bool) {
	if op == "&&" && !isTruthy(left) {
		return FALSE, true
	}
	if op == "||" && isTruthy(left) {
		return TRUE, true
	}

	return nil, false
}

func (e *Evaluator) incStmt(incStmt *ast.IncStmt, ctx *Context) value.Literal {
	left := e.evalLiteral(incStmt.Left, ctx)
	if isError(left) {
		return left
	}

	switch l := left.(type) {
	case *value.Int:
		return e.assignTo(incStmt.Left, nil, &value.Int{Val: l.Val + 1}, ctx)
	case *value.Float:
		return e.assignTo(incStmt.Left, nil, &value.Float{Val: l.Val + 1}, ctx)
	}

	return e.newError(incStmt, ctx, fail.ErrIllegalTypeForInc, left.Type())
}

func (e *Evaluator) decStmt(decInc *ast.DecStmt, ctx *Context) value.Literal {
	left := e.evalLiteral(decInc.Left, ctx)
	if isError(left) {
		return left
	}

	switch l := left.(type) {
	case *value.Int:
		return e.assignTo(decInc.Left, nil, &value.Int{Val: l.Val - 1}, ctx)
	case *value.Float:
		return e.assignTo(decInc.Left, nil, &value.Float{Val: l.Val - 1}, ctx)
	}

	return e.newError(decInc, ctx, fail.ErrIllegalTypeForDec, left.Type())
}

func (e *Evaluator) callExpr(callExp *ast.CallExpr, ctx *Context) value.Literal {
	receiver := e.evalLiteral(callExp.Receiver, ctx)
	if isError(receiver) {
		return receiver
	}

	funcName := callExp.Function.Name
	receiverType := receiver.Type()

	typeFuncs, ok := functions[receiverType]
	if !ok {
		return e.newError(callExp, ctx, fail.ErrFuncNotDefined, receiverType, funcName)
	}

	args := e.evalExpressions(callExp.Arguments, ctx)
	if len(args) == 1 && isError(args[0]) {
		return args[0]
	}

	if builtin, ok := typeFuncs[funcName]; ok {
		return e.callBuiltin(callExp, ctx, builtin, receiver, args)
	}

	if call, ok := e.customCall(receiver, funcName, e.valuesToNativeType(args)); ok {
		return e.invokeCustomFunc(callExp, ctx, call)
	}

	return e.newError(callExp, ctx, fail.ErrFuncNotDefined, receiverType, funcName)
}

func (e *Evaluator) callBuiltin(
	callExp *ast.CallExpr,
	ctx *Context,
	builtin *value.Builtin, // use whatever your actual type is
	receiver value.Literal,
	args []value.Literal,
) value.Literal {
	result, err := builtin.Fn(receiver, args...)
	if err != nil {
		return e.newError(callExp, ctx, "%s", err.Error())
	}

	return result
}

// customCall looks up a user-registered function for the receiver's type and
// returns a thunk that invokes it. The bool is false if none is registered.
func (e *Evaluator) customCall(
	receiver value.Literal,
	funcName string,
	args []any,
) (func() any, bool) {
	switch r := receiver.(type) {
	case *value.Str:
		if fn, ok := e.customFunc.Str[funcName]; ok {
			return func() any { return fn(r.String(), args...) }, true
		}
	case *value.Arr:
		if fn, ok := e.customFunc.Arr[funcName]; ok {
			return func() any { return fn(e.valuesToNativeType(r.Elements), args...) }, true
		}
	case *value.Int:
		if fn, ok := e.customFunc.Int[funcName]; ok {
			return func() any { return fn(int(r.Val), args...) }, true
		}
	case *value.Float:
		if fn, ok := e.customFunc.Float[funcName]; ok {
			return func() any { return fn(r.Val, args...) }, true
		}
	case *value.Bool:
		if fn, ok := e.customFunc.Bool[funcName]; ok {
			return func() any { return fn(r.Val, args...) }, true
		}
	case *value.Obj:
		if fn, ok := e.customFunc.Obj[funcName]; ok {
			return func() any { return fn(r.Native().(map[string]any), args...) }, true
		}
	}

	return nil, false
}

func (e *Evaluator) invokeCustomFunc(
	callExp *ast.CallExpr,
	ctx *Context,
	call func() any,
) (res value.Literal) {
	defer func() {
		if r := recover(); r != nil {
			res = e.newError(callExp, ctx, fail.ErrCustomFuncPanic, callExp.Function.Name, r)
		}
	}()

	return value.NativeToValue(call())
}

func (e *Evaluator) globalCallExpr(globalCallExp *ast.GlobalCallExpr, ctx *Context) value.Literal {
	switch globalCallExp.Name {
	case "defined":
		return e.globalFuncDefined(globalCallExp, ctx)
	case "hasValue":
		return e.globalFuncHasValue(globalCallExp, ctx)
	case "formatDate":
		return e.globalFuncFormatDate(globalCallExp, ctx)
	case "raw":
		return e.globalFuncRaw(globalCallExp, ctx)
	default:
		return e.newError(
			globalCallExp,
			ctx,
			fail.ErrGlobalFuncMissing,
			globalCallExp.Name,
		)
	}
}

func (e *Evaluator) globalFuncDefined(
	globalCallExp *ast.GlobalCallExpr,
	ctx *Context,
) value.Literal {
	for i := range globalCallExp.Arguments {
		evaluated := e.evalLiteral(globalCallExp.Arguments[i], ctx)
		if isUndefinedError(evaluated) {
			return FALSE
		}

		if isError(evaluated) {
			return evaluated
		}

		if isMissingNil(evaluated) {
			return FALSE
		}
	}

	return TRUE
}

func (e *Evaluator) globalFuncHasValue(
	globalCallExp *ast.GlobalCallExpr,
	ctx *Context,
) value.Literal {
	// Check if all arguments are defined first
	areDefined := e.globalFuncDefined(globalCallExp, ctx)
	if isError(areDefined) {
		return areDefined
	}

	if areDefined == FALSE {
		return FALSE
	}

	// At this point, all variables are defined.
	// Checking if they have nullable values.
	for _, exp := range globalCallExp.Arguments {
		arg := e.evalLiteral(exp, ctx)
		if isError(arg) {
			return arg
		}

		if !isTruthy(arg) {
			return FALSE
		}
	}

	return TRUE
}

func (e *Evaluator) globalFuncFormatDate(
	globalCallExpr *ast.GlobalCallExpr,
	ctx *Context,
) value.Literal {
	// Note: We already know that we have 2 arguments since parser ensures that

	date, err := e.globalCallExpectStrArg(globalCallExpr, ctx, 0)
	if err != nil {
		return err
	}

	layout, err := e.globalCallExpectStrArg(globalCallExpr, ctx, 1)
	if err != nil {
		return err
	}

	if date.Val == "" {
		return &value.Str{Val: ""}
	}

	parseLayout := getDateTimeLayout(date.Val)
	if parseLayout == "" {
		return e.newError(globalCallExpr, ctx, fail.ErrFormatDateWrongDate, date.Val)
	}

	newFormat, parseErr := time.Parse(parseLayout, date.Val)
	if parseErr != nil {
		return e.newError(globalCallExpr, ctx, fail.ErrFormatDateParseErr, date.Val, layout.Val)
	}

	return &value.Str{Val: newFormat.Format(layout.Val)}
}

// globalFuncRaw marks the strings in its argument as raw, so they're
// printed without HTML escaping. See value.Raw.
func (e *Evaluator) globalFuncRaw(
	globalCallExpr *ast.GlobalCallExpr,
	ctx *Context,
) value.Literal {
	// We already know that we have 1 argument since parser ensures that
	arg := e.evalLiteral(globalCallExpr.Arguments[0], ctx)
	if isError(arg) {
		return arg
	}

	return value.Raw(arg)
}

func (e *Evaluator) valuesToNativeType(args []value.Literal) []any {
	vals := make([]any, len(args))
	for i := range args {
		vals[i] = args[i].Native()
	}

	return vals
}

func (e *Evaluator) operatorExp(
	op string,
	left,
	right value.Literal,
	leftNode ast.Node,
	ctx *Context,
) value.Literal {
	if op == "==" || op == "!=" {
		return e.comparrisonInfixExp(op, right, left, leftNode, ctx)
	}

	switch l := left.(type) {
	case *value.Int:
		return e.intInfixExp(op, right, l, leftNode, ctx)
	case *value.Float:
		return e.floatInfixExp(op, right, l, leftNode, ctx)
	case *value.Str:
		return e.stringInfixExp(op, right, l, leftNode, ctx)
	}

	return e.newError(leftNode, ctx, fail.ErrCannotUseOperator, op, left.Type(), op, right.Type())
}

func (e *Evaluator) logicalExp(
	op string,
	right,
	left value.Literal,
	leftNode ast.Node,
	ctx *Context,
) value.Literal {
	switch op {
	case "&&":
		return &value.Bool{Val: isTruthy(left) && isTruthy(right)}
	case "||":
		return &value.Bool{Val: isTruthy(left) || isTruthy(right)}
	}

	return e.newError(leftNode, ctx, fail.ErrCannotUseOperator, op, left.Type(), op, right.Type())
}

func (e *Evaluator) intInfixExp(
	op string,
	right value.Literal,
	l *value.Int,
	leftNode ast.Node,
	ctx *Context,
) value.Literal {
	r, ok := right.(*value.Int)
	if !ok {
		return e.newError(leftNode, ctx, fail.ErrCannotUseOperator, op, l.Type(), op, right.Type())
	}

	switch op {
	case "+":
		return &value.Int{Val: l.Val + r.Val}
	case "-":
		return &value.Int{Val: l.Val - r.Val}
	case "*":
		return &value.Int{Val: l.Val * r.Val}
	case "/":
		if r.Val == 0 {
			return e.newError(leftNode, ctx, fail.ErrDivisionByZero)
		}
		return &value.Int{Val: l.Val / r.Val}
	case "%":
		if r.Val == 0 {
			return e.newError(leftNode, ctx, fail.ErrDivisionByZero)
		}
		return &value.Int{Val: l.Val % r.Val}
	case ">":
		return nativeBoolToBoolObj(l.Val > r.Val)
	case "<":
		return nativeBoolToBoolObj(l.Val < r.Val)
	case ">=":
		return nativeBoolToBoolObj(l.Val >= r.Val)
	case "<=":
		return nativeBoolToBoolObj(l.Val <= r.Val)
	}

	return e.newError(leftNode, ctx, fail.ErrCannotUseOperator, op, l.Type(), op, right.Type())
}

func (e *Evaluator) comparrisonInfixExp(
	op string, // == or !=
	right,
	left value.Literal,
	leftNode ast.Node,
	ctx *Context,
) value.Literal {
	if left.Type() != right.Type() {
		return nativeBoolToBoolObj(op == "!=")
	}
	var areEqual bool

	switch l := left.(type) {
	case *value.Int:
		areEqual = l.Val == right.(*value.Int).Val
	case *value.Float:
		areEqual = l.Val == right.(*value.Float).Val
	case *value.Str:
		areEqual = l.Val == right.(*value.Str).Val
	case *value.Bool:
		areEqual = l.Val == right.(*value.Bool).Val
	case *value.Arr, *value.Obj:
		areEqual = literalsEqual(left, right)
	case *value.Nil:
		areEqual = true
	default:
		e.newError(leftNode, ctx, fail.ErrCannotUseOperator, op, l.Type(), op, right.Type())
	}

	if op == "!=" {
		areEqual = !areEqual
	}

	return nativeBoolToBoolObj(areEqual)
}

func (e *Evaluator) stringInfixExp(
	op string,
	right value.Literal,
	l *value.Str,
	leftNode ast.Node,
	ctx *Context,
) value.Literal {
	r, ok := right.(*value.Str)
	if !ok {
		return e.newError(leftNode, ctx, fail.ErrCannotUseOperator, op, l.Type(), op, right.Type())
	}

	if op == "+" {
		return &value.Str{Val: l.Val + r.Val}
	}

	return e.newError(leftNode, ctx, fail.ErrCannotUseOperator, op, l.Type(), op, right.Type())
}

func (e *Evaluator) floatInfixExp(
	op string,
	right value.Literal,
	l *value.Float,
	leftNode ast.Node,
	ctx *Context,
) value.Literal {
	r, ok := right.(*value.Float)
	if !ok {
		return e.newError(leftNode, ctx, fail.ErrCannotUseOperator, op, l.Type(), op, right.Type())
	}

	switch op {
	case "+":
		return &value.Float{Val: l.Val + r.Val}
	case "-":
		return &value.Float{Val: l.Val - r.Val}
	case "*":
		return &value.Float{Val: l.Val * r.Val}
	case "/":
		if r.Val == 0 {
			return e.newError(leftNode, ctx, fail.ErrDivisionByZero)
		}
		return &value.Float{Val: l.Val / r.Val}
	case ">":
		return nativeBoolToBoolObj(l.Val > r.Val)
	case "<":
		return nativeBoolToBoolObj(l.Val < r.Val)
	case ">=":
		return nativeBoolToBoolObj(l.Val >= r.Val)
	case "<=":
		return nativeBoolToBoolObj(l.Val <= r.Val)
	}

	return e.newError(leftNode, ctx, fail.ErrCannotUseOperator, op, l.Type(), op, right.Type())
}

func (e *Evaluator) minusPrefixOpExp(
	right value.Literal,
	node ast.Node,
	ctx *Context,
) value.Literal {
	switch r := right.(type) {
	case *value.Int:
		return &value.Int{Val: -r.Val}
	case *value.Float:
		return &value.Float{Val: -r.Val}
	}

	return e.newError(node, ctx, fail.ErrPrefixOpIsWrong, "-", right.Type())
}

func (e *Evaluator) bangOpExp(right value.Literal, node ast.Node, ctx *Context) value.Literal {
	switch right := right.(type) {
	case *value.Bool:
		return nativeBoolToBoolObj(!right.Val)
	case *value.Nil:
		return TRUE
	}

	return e.newError(node, ctx, fail.ErrPrefixOpIsWrong, "!", right.Type())
}

func (e *Evaluator) globalCallExpectStrArg(
	call *ast.GlobalCallExpr,
	ctx *Context,
	argIdx int,
) (*value.Str, *value.Error) {
	val := e.evalLiteral(call.Arguments[argIdx], ctx)
	if isError(val) {
		return nil, val.(*value.Error)
	}

	str, ok := val.(*value.Str)
	if !ok {
		return nil, e.newError(
			call,
			ctx,
			fail.ErrGlobalFuncWrongType,
			call.Name,
			value.STR_VAL,
			argIdx+1,
			val.Type(),
		)
	}

	return str, nil
}

func (e *Evaluator) newError(node ast.Node, ctx *Context, format string, a ...any) *value.Error {
	return &value.Error{
		Err:     fail.New(node.Pos(), ctx.absPath, fail.OriginEval, format, a...),
		ErrorID: format,
	}
}

func (e *Evaluator) circularAssignError(
	left ast.Expression,
	rightExpr ast.Expression,
	ctx *Context,
) value.Literal {
	return e.newError(
		left,
		ctx,
		fail.ErrCircularReference,
		exprToText(rightExpr),
		exprToText(left),
	)
}
