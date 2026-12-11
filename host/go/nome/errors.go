package nome

import (
	"errors"
	"fmt"
	"runtime"
	"runtime/debug"

	"nome/diag"
	"nome/port"
)

// A LIBRARY NEVER PANICS AT ITS CALLER (D1474 (b), D1484; owner decision
// 2026-12-03). Inside the engine a refusal, a limit breach or a broken
// executor contract still never returns -- kin's `panic`, the port's
// `limit-breach` -- because that is what lets kin carry on after a check.
// Every SDK entry point catches it and answers an *Error instead, with the
// same sentence the panic carried. An unexpected runtime panic (an index out
// of range, a nil map) -- a bug in nome, or a panic in an embedder's own
// expander or resolver -- becomes an *Error of kind KindInternal, which says
// so, and keeps the stack. Which kind a diagnostic is, and its
// name, is kin's (`nome.diag`), so the four SDKs agree.

// Kind is what sort of failure an *Error is. The words are the same in every
// SDK: Rust's `nome::ErrorKind`, Java's and C#'s `NomeException.kind()`.
type Kind string

const (
	// KindLimit is a bound of SPEC 5.5 reached; Name is the limit's
	// (`pixels-total`), its `NOME_LIMIT_*` name in lower case with hyphens.
	KindLimit Kind = "limit"
	// KindRefused is a named refusal: a conformance profile the document
	// cannot meet, a combination of settings nome will not write, a pack the
	// render required, an expansion cycle. Name is the diagnostic's name.
	KindRefused Kind = "refused"
	// KindTree is a document that is not a tree: an XML well-formedness
	// error, a TreeBuilder refusal.
	KindTree Kind = "tree"
	// KindConfig is a setting, limit or pack nome does not have, or a value a
	// setting does not take.
	KindConfig Kind = "config"
	// KindExecutor is an executor that broke the parallel-for contract.
	KindExecutor Kind = "executor"
	// KindInternal is no diagnostic nome names: a bug in nome (an invariant
	// that failed, a runtime panic) or a panic in an embedder's callback.
	// Stack holds where.
	KindInternal Kind = "internal"
)

// The sentinels errors.Is matches an *Error against, one per Kind. ErrTree is
// in tree.go and is also what an *XMLError unwraps to.
var (
	ErrLimit    = errors.New("nome: limit")
	ErrRefused  = errors.New("nome: refused")
	ErrConfig   = errors.New("nome: config")
	ErrExecutor = errors.New("nome: executor")
	ErrInternal = errors.New("nome: internal")
)

// Error is every failure an SDK entry point answers.
type Error struct {
	Kind Kind
	// Name is the named diagnostic (`pdf-ua-figure-alt`, `pixels-total`,
	// `executor-contract`), or "" for a diagnostic with no name.
	Name string
	// Message is the diagnostic's sentence, exactly as nome words it in every
	// host, unchanged from the panic that carried it.
	Message string
	// Stack is the goroutine's stack where an internal error was raised; ""
	// for the other kinds.
	Stack string
	// Cause is what was recovered, for an internal error: a runtime.Error,
	// an error, or the panic value.
	Cause any
}

func (e *Error) Error() string { return e.Message }

// Is matches the sentinel for e's Kind.
func (e *Error) Is(target error) bool {
	switch target {
	case ErrLimit:
		return e.Kind == KindLimit
	case ErrRefused:
		return e.Kind == KindRefused
	case ErrTree:
		return e.Kind == KindTree
	case ErrConfig:
		return e.Kind == KindConfig
	case ErrExecutor:
		return e.Kind == KindExecutor
	case ErrInternal:
		return e.Kind == KindInternal
	}
	return false
}

// Unwrap is the recovered value when it was an error.
func (e *Error) Unwrap() error {
	if err, ok := e.Cause.(error); ok {
		return err
	}
	return nil
}

// kindOf is kin's word for kind k.
func kindOf(k int32) Kind {
	w := port.NewBytes()
	diag.DgKindWord(k, w)
	return Kind(w.V)
}

// diagnosed is the *Error a diagnostic's sentence is, by kin's table.
func diagnosed(msg string) *Error {
	b := []byte(msg)
	name := port.NewBytes()
	diag.DgName(b, name)
	return &Error{Kind: kindOf(diag.DgKind(b)), Name: string(name.V), Message: msg}
}

// configError is a configuration refusal the host words itself.
func configError(msg string) *Error {
	e := diagnosed(msg)
	e.Kind = KindConfig
	return e
}

// asError is what a recovered panic value r is.
func asError(r any) *Error {
	switch v := r.(type) {
	case *Error:
		return v
	case runtime.Error:
		return &Error{Kind: KindInternal, Message: v.Error(),
			Stack: string(debug.Stack()), Cause: v}
	}
	var msg string
	switch v := r.(type) {
	case error:
		msg = v.Error()
	case string:
		msg = v
	default:
		msg = fmt.Sprint(v)
	}
	e := diagnosed(msg)
	// BG1a: a sink's or a spill's failure keeps the writer's error as its cause.
	if f, ok := r.(*port.PortFailure); ok && f.Err != nil {
		e.Cause = f.Err
	}
	if e.Kind == KindInternal {
		e.Stack = string(debug.Stack())
		e.Cause = r
	}
	return e
}

// recovered turns a panic in progress into *err. It must be deferred directly
// (`defer recovered(&err)`): recover only answers in the deferred call itself.
func recovered(err *error) {
	if r := recover(); r != nil {
		*err = asError(r)
	}
}
