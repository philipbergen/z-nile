// Package sigguard enforces static signal-safety rules over Go sources and tests using go/ast.
package sigguard

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode"
)

// Violation reports one static signal-safety rule break in a Go source or test file.
type Violation struct {
	File    string
	Line    int
	Rule    string
	Message string
}

var (
	// Matches shell kill with optional signal flags, explicit --, then 0 or a negative target.
	shellKillDashDashRe = regexp.MustCompile(`\bkill(?:\s+(?:-s\s+[A-Za-z0-9]+|-[A-Za-z0-9]+))*\s+--\s+(?:0(?:$|[;\s|&)])|-[0-9$"'%{])`)
	// Matches shell kill with at least one signal flag, then 0 or a negative target.
	shellKillWithSigRe = regexp.MustCompile(`\bkill\s+(?:-s\s+[A-Za-z0-9]+|-[A-Za-z0-9]+)\s+(?:0(?:$|[;\s|&)])|-[0-9$"'%{])`)
	// Matches bare shell kill with target 0 or a negative variable/format target.
	shellKillBareRe = regexp.MustCompile(`\bkill\s+(?:0(?:$|[;\s|&)])|-[$"'%{])`)
	// Matches shell kill targeting process group 0 (forbidden even inside internal/proc/signal.go).
	shellKillZeroRe = regexp.MustCompile(`\bkill(?:\s+(?:-s\s+[A-Za-z0-9]+|-[A-Za-z0-9]+))*(?:\s+--)?\s+0(?:$|[;\s|&)])`)
	// Matches the left side of a string concatenation ending in a shell kill with a trailing minus sign.
	shellKillConcatRe = regexp.MustCompile(`\bkill(?:\s+(?:-s\s+[A-Za-z0-9]+|-[A-Za-z0-9]+))*(?:\s+--)?\s+-$`)
)

type importInfo struct {
	syscallPkgs  map[string]bool
	dotSyscall   bool
	osPkgs       map[string]bool
	dotOS        bool
	procPkgs     map[string]bool
	dotProc      bool
	execPkgs     map[string]bool
	dotExec      bool
	osSignalPkgs map[string]bool
	fmtPkgs      map[string]bool
	strconvPkgs  map[string]bool
}

type scopeEnv struct {
	consts          map[string]int64
	intVals         map[string][]int64
	sliceVals       map[string][]int64
	structSliceVals map[string][]map[string]int64
	structItemVals  map[string]map[string][]int64
}

func newScopeEnv(consts map[string]int64) *scopeEnv {
	return &scopeEnv{
		consts:          consts,
		intVals:         make(map[string][]int64),
		sliceVals:       make(map[string][]int64),
		structSliceVals: make(map[string][]map[string]int64),
		structItemVals:  make(map[string]map[string][]int64),
	}
}

func (e *scopeEnv) clone() *scopeEnv {
	c := &scopeEnv{
		consts:          make(map[string]int64, len(e.consts)),
		intVals:         make(map[string][]int64, len(e.intVals)),
		sliceVals:       make(map[string][]int64, len(e.sliceVals)),
		structSliceVals: make(map[string][]map[string]int64, len(e.structSliceVals)),
		structItemVals:  make(map[string]map[string][]int64, len(e.structItemVals)),
	}
	for k, v := range e.consts {
		c.consts[k] = v
	}
	for k, v := range e.intVals {
		c.intVals[k] = append([]int64(nil), v...)
	}
	for k, v := range e.sliceVals {
		c.sliceVals[k] = append([]int64(nil), v...)
	}
	for k, v := range e.structSliceVals {
		c.structSliceVals[k] = append([]map[string]int64(nil), v...)
	}
	for k, m := range e.structItemVals {
		cm := make(map[string][]int64, len(m))
		for fk, fv := range m {
			cm[fk] = append([]int64(nil), fv...)
		}
		c.structItemVals[k] = cm
	}
	return c
}

type checker struct {
	fset          *token.FileSet
	relPath       string
	normPath      string
	isSignalOwner bool
	isMainCmd     bool
	isProcPkg     bool
	isTestFile    bool
	imp           importInfo
	violations    []Violation
}

func (c *checker) add(pos token.Pos, rule, msg string) {
	line := c.fset.Position(pos).Line
	c.violations = append(c.violations, Violation{
		File:    c.relPath,
		Line:    line,
		Rule:    rule,
		Message: msg,
	})
}

func collectImports(f *ast.File) importInfo {
	imp := importInfo{
		syscallPkgs:  make(map[string]bool),
		osPkgs:       make(map[string]bool),
		procPkgs:     make(map[string]bool),
		execPkgs:     make(map[string]bool),
		osSignalPkgs: make(map[string]bool),
		fmtPkgs:      make(map[string]bool),
		strconvPkgs:  make(map[string]bool),
	}
	for _, spec := range f.Imports {
		path, err := strconv.Unquote(spec.Path.Value)
		if err != nil {
			continue
		}
		local := ""
		if spec.Name != nil {
			local = spec.Name.Name
		} else {
			if idx := strings.LastIndexByte(path, '/'); idx >= 0 {
				local = path[idx+1:]
			} else {
				local = path
			}
		}
		if local == "_" {
			continue
		}
		switch path {
		case "syscall", "golang.org/x/sys/unix":
			if local == "." {
				imp.dotSyscall = true
			} else {
				imp.syscallPkgs[local] = true
			}
		case "os":
			if local == "." {
				imp.dotOS = true
			} else {
				imp.osPkgs[local] = true
			}
		case "znile/internal/proc":
			if local == "." {
				imp.dotProc = true
			} else {
				imp.procPkgs[local] = true
			}
		case "os/exec":
			if local == "." {
				imp.dotExec = true
			} else {
				imp.execPkgs[local] = true
			}
		case "os/signal":
			if local != "." {
				imp.osSignalPkgs[local] = true
			}
		case "fmt":
			if local != "." {
				imp.fmtPkgs[local] = true
			}
		case "strconv":
			if local != "." {
				imp.strconvPkgs[local] = true
			}
		}
	}
	return imp
}

func evalConstExpr(expr ast.Expr, consts map[string]int64) (int64, bool) {
	switch e := expr.(type) {
	case *ast.BasicLit:
		if e.Kind == token.INT {
			v, err := strconv.ParseInt(e.Value, 0, 64)
			return v, err == nil
		}
	case *ast.ParenExpr:
		return evalConstExpr(e.X, consts)
	case *ast.UnaryExpr:
		v, ok := evalConstExpr(e.X, consts)
		if !ok {
			return 0, false
		}
		switch e.Op {
		case token.ADD:
			return v, true
		case token.SUB:
			return -v, true
		}
	case *ast.BinaryExpr:
		l, lok := evalConstExpr(e.X, consts)
		r, rok := evalConstExpr(e.Y, consts)
		if !lok || !rok {
			return 0, false
		}
		switch e.Op {
		case token.ADD:
			return l + r, true
		case token.SUB:
			return l - r, true
		}
	case *ast.Ident:
		if v, ok := consts[e.Name]; ok {
			return v, true
		}
	}
	return 0, false
}

func collectTopConsts(f *ast.File) map[string]int64 {
	consts := make(map[string]int64)
	var specs []*ast.ValueSpec
	for _, decl := range f.Decls {
		gd, ok := decl.(*ast.GenDecl)
		if !ok || gd.Tok != token.CONST {
			continue
		}
		for _, s := range gd.Specs {
			if vs, ok := s.(*ast.ValueSpec); ok {
				specs = append(specs, vs)
			}
		}
	}
	for pass := 0; pass < 4; pass++ {
		changed := false
		for _, vs := range specs {
			for i, name := range vs.Names {
				if name.Name == "_" || i >= len(vs.Values) {
					continue
				}
				if _, exists := consts[name.Name]; exists {
					continue
				}
				if v, ok := evalConstExpr(vs.Values[i], consts); ok {
					consts[name.Name] = v
					changed = true
				}
			}
		}
		if !changed {
			break
		}
	}
	return consts
}

func (e *scopeEnv) evalInts(expr ast.Expr) []int64 {
	switch x := expr.(type) {
	case *ast.BasicLit:
		if x.Kind == token.INT {
			if v, err := strconv.ParseInt(x.Value, 0, 64); err == nil {
				return []int64{v}
			}
		}
	case *ast.ParenExpr:
		return e.evalInts(x.X)
	case *ast.UnaryExpr:
		vals := e.evalInts(x.X)
		if len(vals) == 0 {
			return nil
		}
		switch x.Op {
		case token.ADD:
			return vals
		case token.SUB:
			out := make([]int64, len(vals))
			for i, v := range vals {
				out[i] = -v
			}
			return out
		}
	case *ast.BinaryExpr:
		ls := e.evalInts(x.X)
		rs := e.evalInts(x.Y)
		if len(ls) == 1 && len(rs) == 1 {
			switch x.Op {
			case token.ADD:
				return []int64{ls[0] + rs[0]}
			case token.SUB:
				return []int64{ls[0] - rs[0]}
			}
		}
	case *ast.Ident:
		if vs, ok := e.intVals[x.Name]; ok {
			return vs
		}
		if v, ok := e.consts[x.Name]; ok {
			return []int64{v}
		}
	case *ast.SelectorExpr:
		if id, ok := x.X.(*ast.Ident); ok {
			if fields, ok := e.structItemVals[id.Name]; ok {
				return fields[x.Sel.Name]
			}
		}
	}
	return nil
}

func isIntTypeExpr(expr ast.Expr) bool {
	id, ok := expr.(*ast.Ident)
	if !ok {
		return false
	}
	switch id.Name {
	case "int", "int8", "int16", "int32", "int64":
		return true
	}
	return false
}

func (e *scopeEnv) evalIntSlice(expr ast.Expr) []int64 {
	if id, ok := expr.(*ast.Ident); ok {
		if vs, exists := e.sliceVals[id.Name]; exists {
			return vs
		}
		return nil
	}
	cl, ok := expr.(*ast.CompositeLit)
	if !ok {
		return nil
	}
	at, ok := cl.Type.(*ast.ArrayType)
	if !ok || !isIntTypeExpr(at.Elt) {
		return nil
	}
	var out []int64
	for _, elt := range cl.Elts {
		out = append(out, e.evalInts(elt)...)
	}
	return out
}

func structFieldOrder(st *ast.StructType) []string {
	var names []string
	if st == nil || st.Fields == nil {
		return nil
	}
	for _, f := range st.Fields.List {
		if len(f.Names) == 0 {
			names = append(names, "")
			continue
		}
		for _, n := range f.Names {
			names = append(names, n.Name)
		}
	}
	return names
}

func (e *scopeEnv) evalStructSlice(expr ast.Expr) []map[string]int64 {
	if id, ok := expr.(*ast.Ident); ok {
		if vs, exists := e.structSliceVals[id.Name]; exists {
			return vs
		}
		return nil
	}
	cl, ok := expr.(*ast.CompositeLit)
	if !ok {
		return nil
	}
	at, ok := cl.Type.(*ast.ArrayType)
	if !ok {
		return nil
	}
	var fieldNames []string
	if st, ok := at.Elt.(*ast.StructType); ok {
		fieldNames = structFieldOrder(st)
	}
	var out []map[string]int64
	for _, elt := range cl.Elts {
		itemLit, ok := elt.(*ast.CompositeLit)
		if !ok {
			continue
		}
		rec := make(map[string]int64)
		for idx, fe := range itemLit.Elts {
			if kv, ok := fe.(*ast.KeyValueExpr); ok {
				if keyIdent, ok := kv.Key.(*ast.Ident); ok {
					if vs := e.evalInts(kv.Value); len(vs) == 1 {
						rec[keyIdent.Name] = vs[0]
					}
				}
			} else if idx < len(fieldNames) && fieldNames[idx] != "" {
				if vs := e.evalInts(fe); len(vs) == 1 {
					rec[fieldNames[idx]] = vs[0]
				}
			}
		}
		if len(rec) > 0 {
			out = append(out, rec)
		}
	}
	return out
}

// splitWords splits a camelCase or snake_case identifier into lowercased words.
func splitWords(name string) []string {
	var words []string
	runes := []rune(name)
	start := 0
	for i := 0; i < len(runes); i++ {
		r := runes[i]
		if r == '_' {
			if i > start {
				words = append(words, strings.ToLower(string(runes[start:i])))
			}
			start = i + 1
			continue
		}
		if i > start && unicode.IsUpper(r) && unicode.IsLower(runes[i-1]) {
			words = append(words, strings.ToLower(string(runes[start:i])))
			start = i
		}
	}
	if start < len(runes) {
		words = append(words, strings.ToLower(string(runes[start:])))
	}
	return words
}

func isMatchedSignalFuncName(name string) bool {
	switch name {
	case "ProbeGroup", "ProbeGroupWith", "ProbePID", "ProbePIDWith", "StopOwnGroupWith":
		return true
	}
	for _, w := range splitWords(name) {
		if w == "kill" || w == "signal" {
			return true
		}
	}
	return false
}

func (c *checker) isSyscallPkgIdent(expr ast.Expr) bool {
	id, ok := expr.(*ast.Ident)
	return ok && c.imp.syscallPkgs[id.Name]
}

func (c *checker) isOSPkgIdent(expr ast.Expr) bool {
	id, ok := expr.(*ast.Ident)
	return ok && c.imp.osPkgs[id.Name]
}

func (c *checker) isProcPkgIdent(expr ast.Expr) bool {
	id, ok := expr.(*ast.Ident)
	return ok && c.imp.procPkgs[id.Name]
}

func (c *checker) isExecPkgIdent(expr ast.Expr) bool {
	id, ok := expr.(*ast.Ident)
	return ok && c.imp.execPkgs[id.Name]
}

func (c *checker) isOSSignalPkgIdent(expr ast.Expr) bool {
	id, ok := expr.(*ast.Ident)
	return ok && c.imp.osSignalPkgs[id.Name]
}

func (c *checker) isNilOrRealSignalFn(expr ast.Expr) bool {
	switch x := expr.(type) {
	case *ast.Ident:
		if x.Name == "nil" {
			return true
		}
		if c.imp.dotSyscall && x.Name == "Kill" {
			return true
		}
		if c.imp.dotProc || c.isProcPkg {
			switch x.Name {
			case "SignalPID", "SignalGroup", "KillGroup", "ProbePID", "ProbeGroup", "StopOwnGroup":
				return true
			}
		}
	case *ast.SelectorExpr:
		if c.isSyscallPkgIdent(x.X) && x.Sel.Name == "Kill" {
			return true
		}
		if c.isProcPkgIdent(x.X) {
			switch x.Sel.Name {
			case "SignalPID", "SignalGroup", "KillGroup", "ProbePID", "ProbeGroup", "StopOwnGroup":
				return true
			}
		}
	}
	return false
}

func isShellGroupKill(s string) bool {
	return shellKillDashDashRe.MatchString(s) || shellKillWithSigRe.MatchString(s) || shellKillBareRe.MatchString(s)
}

func firstShellKillIndex(s string) int {
	best := -1
	for _, re := range []*regexp.Regexp{shellKillDashDashRe, shellKillWithSigRe, shellKillBareRe} {
		if loc := re.FindStringIndex(s); loc != nil && (best < 0 || loc[0] < best) {
			best = loc[0]
		}
	}
	return best
}

func (c *checker) checkStringLit(lit *ast.BasicLit) {
	if lit.Kind != token.STRING {
		return
	}
	val, err := strconv.Unquote(lit.Value)
	if err != nil {
		return
	}
	if c.isSignalOwner {
		if shellKillZeroRe.MatchString(val) {
			c.add(lit.Pos(), "unguarded-shell-group-kill", "shell lifeline in internal/proc/signal.go must not target process group 0")
			return
		}
		if idx := firstShellKillIndex(val); idx >= 0 {
			before := val[:idx]
			if !strings.Contains(before, "-gt 1") {
				c.add(lit.Pos(), "unguarded-shell-group-kill", "shell group-kill in internal/proc/signal.go must validate target with -gt 1 before kill")
			}
		}
		return
	}
	if isShellGroupKill(val) {
		c.add(lit.Pos(), "unguarded-shell-group-kill", "unguarded shell group-kill literal outside internal/proc/signal.go; route lifelines through internal/proc")
	}
}

func (c *checker) checkBinaryConcat(bin *ast.BinaryExpr) {
	if c.isSignalOwner || bin.Op != token.ADD {
		return
	}
	lit, ok := bin.X.(*ast.BasicLit)
	if !ok || lit.Kind != token.STRING {
		return
	}
	val, err := strconv.Unquote(lit.Value)
	if err != nil {
		return
	}
	if shellKillConcatRe.MatchString(val) {
		c.add(bin.Pos(), "unguarded-shell-group-kill", "unguarded shell group-kill string concatenation outside internal/proc/signal.go; route through internal/proc")
	}
}

func (c *checker) isNegFormattedArg(expr ast.Expr, env *scopeEnv) bool {
	switch x := expr.(type) {
	case *ast.BasicLit:
		if x.Kind == token.STRING {
			if s, err := strconv.Unquote(x.Value); err == nil {
				return s == "0" || strings.HasPrefix(s, "-")
			}
		}
	case *ast.BinaryExpr:
		if x.Op == token.ADD {
			if lit, ok := x.X.(*ast.BasicLit); ok && lit.Kind == token.STRING {
				if s, err := strconv.Unquote(lit.Value); err == nil && strings.HasPrefix(s, "-") {
					return true
				}
			}
		}
	case *ast.CallExpr:
		if sel, ok := x.Fun.(*ast.SelectorExpr); ok {
			if id, ok := sel.X.(*ast.Ident); ok {
				if c.imp.fmtPkgs[id.Name] && sel.Sel.Name == "Sprintf" && len(x.Args) >= 1 {
					if lit, ok := x.Args[0].(*ast.BasicLit); ok && lit.Kind == token.STRING {
						if s, err := strconv.Unquote(lit.Value); err == nil && (s == "0" || strings.HasPrefix(s, "-")) {
							return true
						}
					}
				}
				if c.imp.strconvPkgs[id.Name] && (sel.Sel.Name == "Itoa" || sel.Sel.Name == "FormatInt") && len(x.Args) >= 1 {
					if u, ok := x.Args[0].(*ast.UnaryExpr); ok && u.Op == token.SUB {
						return true
					}
					for _, v := range env.evalInts(x.Args[0]) {
						if v <= 0 {
							return true
						}
					}
				}
			}
		}
	}
	return false
}

func (c *checker) checkExecKill(call *ast.CallExpr, env *scopeEnv) {
	if c.isSignalOwner {
		return
	}
	argOffset := -1
	switch fn := call.Fun.(type) {
	case *ast.SelectorExpr:
		if c.isExecPkgIdent(fn.X) {
			if fn.Sel.Name == "Command" {
				argOffset = 0
			} else if fn.Sel.Name == "CommandContext" {
				argOffset = 1
			}
		}
	case *ast.Ident:
		if c.imp.dotExec {
			if fn.Name == "Command" {
				argOffset = 0
			} else if fn.Name == "CommandContext" {
				argOffset = 1
			}
		}
	}
	if argOffset < 0 || len(call.Args) <= argOffset+1 {
		return
	}
	progLit, ok := call.Args[argOffset].(*ast.BasicLit)
	if !ok || progLit.Kind != token.STRING {
		return
	}
	prog, err := strconv.Unquote(progLit.Value)
	if err != nil || (prog != "kill" && !strings.HasSuffix(prog, "/kill")) {
		return
	}
	rest := call.Args[argOffset+1:]
	i := 0
	sawSig := false
	for i < len(rest) {
		if lit, ok := rest[i].(*ast.BasicLit); ok && lit.Kind == token.STRING {
			s, err := strconv.Unquote(lit.Value)
			if err == nil {
				if s == "--" {
					i++
					break
				}
				if (s == "-s" || s == "-n") && i+1 < len(rest) {
					sawSig = true
					i += 2
					continue
				}
				if !sawSig && strings.HasPrefix(s, "-") && i+1 < len(rest) {
					sawSig = true
					i++
					continue
				}
			}
		}
		break
	}
	for ; i < len(rest); i++ {
		if c.isNegFormattedArg(rest[i], env) {
			c.add(call.Pos(), "unguarded-shell-group-kill", "exec.Command kill with 0 or negative process-group target outside internal/proc/signal.go; use internal/proc")
			return
		}
	}
}

func (c *checker) checkSyscallOrOSNode(n ast.Node) {
	switch x := n.(type) {
	case *ast.SelectorExpr:
		if !c.isSignalOwner {
			if c.isSyscallPkgIdent(x.X) && x.Sel.Name == "Kill" {
				c.add(x.Pos(), "unguarded-syscall-kill", "direct syscall.Kill reference outside internal/proc/signal.go; use internal/proc")
			}
			if c.isOSPkgIdent(x.X) && x.Sel.Name == "FindProcess" {
				c.add(x.Pos(), "unguarded-syscall-kill", "os.FindProcess outside internal/proc/signal.go; use internal/proc")
			}
		}
		if !c.isSignalOwner && !c.isMainCmd {
			if c.isProcPkgIdent(x.X) && x.Sel.Name == "StopOwnGroup" {
				c.add(x.Pos(), "unguarded-syscall-kill", "proc.StopOwnGroup is allowed only in cmd/zn/main.go; tests must use proc.StopOwnGroupWith with an injected SignalFunc")
			}
		}
	case *ast.CompositeLit:
		if !c.isSignalOwner {
			switch typ := x.Type.(type) {
			case *ast.SelectorExpr:
				if c.isOSPkgIdent(typ.X) && typ.Sel.Name == "Process" {
					c.add(x.Pos(), "unguarded-syscall-kill", "os.Process composite literal outside internal/proc/signal.go; use internal/proc")
				}
			case *ast.Ident:
				if c.imp.dotOS && typ.Name == "Process" {
					c.add(x.Pos(), "unguarded-syscall-kill", "os.Process composite literal outside internal/proc/signal.go; use internal/proc")
				}
			}
		}
	case *ast.CallExpr:
		if !c.isSignalOwner {
			if c.isSyscallKillCall(x) {
				c.add(x.Pos(), "unguarded-syscall-kill", "raw SYS_KILL syscall outside internal/proc/signal.go; use internal/proc")
			}
			if id, ok := x.Fun.(*ast.Ident); ok {
				if c.imp.dotSyscall && id.Name == "Kill" {
					c.add(x.Pos(), "unguarded-syscall-kill", "dot-imported syscall.Kill outside internal/proc/signal.go; use internal/proc")
				}
				if c.imp.dotOS && id.Name == "FindProcess" {
					c.add(x.Pos(), "unguarded-syscall-kill", "dot-imported os.FindProcess outside internal/proc/signal.go; use internal/proc")
				}
			}
		}
		if !c.isSignalOwner && !c.isMainCmd {
			if id, ok := x.Fun.(*ast.Ident); ok && (c.imp.dotProc || c.isProcPkg) && id.Name == "StopOwnGroup" {
				c.add(x.Pos(), "unguarded-syscall-kill", "StopOwnGroup is allowed only in cmd/zn/main.go; tests must use StopOwnGroupWith with an injected SignalFunc")
			}
		}
	}
}

func (c *checker) isSyscallKillCall(call *ast.CallExpr) bool {
	if len(call.Args) == 0 {
		return false
	}
	isRaw := false
	switch fn := call.Fun.(type) {
	case *ast.SelectorExpr:
		if c.isSyscallPkgIdent(fn.X) {
			switch fn.Sel.Name {
			case "Syscall", "Syscall6", "RawSyscall", "RawSyscall6":
				isRaw = true
			}
		}
	case *ast.Ident:
		if c.imp.dotSyscall {
			switch fn.Name {
			case "Syscall", "Syscall6", "RawSyscall", "RawSyscall6":
				isRaw = true
			}
		}
	}
	if !isRaw {
		return false
	}
	switch a0 := call.Args[0].(type) {
	case *ast.SelectorExpr:
		return c.isSyscallPkgIdent(a0.X) && a0.Sel.Name == "SYS_KILL"
	case *ast.Ident:
		return c.imp.dotSyscall && a0.Name == "SYS_KILL"
	}
	return false
}

func (c *checker) checkSignalTargetCall(call *ast.CallExpr, env *scopeEnv) {
	if c.isSignalOwner {
		return
	}
	var funcName string
	switch fn := call.Fun.(type) {
	case *ast.Ident:
		funcName = fn.Name
	case *ast.SelectorExpr:
		if c.isOSSignalPkgIdent(fn.X) {
			return
		}
		if c.isSyscallPkgIdent(fn.X) && fn.Sel.Name == "Kill" {
			return // already caught by Rule R9
		}
		if selX, ok := fn.X.(*ast.SelectorExpr); ok && selX.Sel.Name == "Process" && (fn.Sel.Name == "Kill" || fn.Sel.Name == "Signal") {
			return
		}
		funcName = fn.Sel.Name
	default:
		return
	}
	if !isMatchedSignalFuncName(funcName) {
		return
	}
	if funcName == "StopOwnGroupWith" {
		if c.isTestFile && len(call.Args) >= 1 && c.isNilOrRealSignalFn(call.Args[0]) {
			c.add(call.Pos(), "nil-or-real-signal-fn", "StopOwnGroupWith in tests must pass a non-nil injected recording SignalFunc")
		}
		return
	}

	if strings.HasSuffix(funcName, "With") {
		if len(call.Args) < 2 {
			return
		}
		limit := int64(1)
		if funcName == "ProbePIDWith" {
			limit = 0
		}
		vals := env.evalInts(call.Args[1])
		for _, v := range vals {
			if v <= limit {
				if c.isNilOrRealSignalFn(call.Args[0]) {
					c.add(call.Pos(), "nil-or-real-signal-fn", fmt.Sprintf("%s with target %d must pass a non-nil injected recording SignalFunc", funcName, v))
				}
				return
			}
		}
		return
	}

	if len(call.Args) < 1 {
		return
	}
	limit := int64(1)
	if funcName == "ProbePID" {
		limit = 0
	}
	vals := env.evalInts(call.Args[0])
	for _, v := range vals {
		if v <= limit {
			c.add(call.Pos(), "unsafe-target-without-injected-signal", fmt.Sprintf("%s called with unsafe target %d without an injected SignalFunc; use a *With variant with a recording SignalFunc", funcName, v))
			return
		}
	}
}

func (c *checker) inspectExpr(expr ast.Expr, env *scopeEnv) {
	if expr == nil {
		return
	}
	ast.Inspect(expr, func(n ast.Node) bool {
		if n == nil {
			return false
		}
		if fl, ok := n.(*ast.FuncLit); ok {
			c.checkBlock(fl.Body, env.clone())
			return false
		}
		c.checkSyscallOrOSNode(n)
		switch x := n.(type) {
		case *ast.BasicLit:
			c.checkStringLit(x)
		case *ast.BinaryExpr:
			c.checkBinaryConcat(x)
		case *ast.CallExpr:
			c.checkExecKill(x, env)
			c.checkSignalTargetCall(x, env)
		}
		return true
	})
}

func (c *checker) recordBinding(lhs ast.Expr, rhs ast.Expr, env *scopeEnv) {
	id, ok := lhs.(*ast.Ident)
	if !ok || id.Name == "_" {
		return
	}
	delete(env.intVals, id.Name)
	delete(env.sliceVals, id.Name)
	delete(env.structSliceVals, id.Name)
	delete(env.structItemVals, id.Name)
	if vs := env.evalInts(rhs); len(vs) > 0 {
		env.intVals[id.Name] = vs
		return
	}
	if sv := env.evalIntSlice(rhs); len(sv) > 0 {
		env.sliceVals[id.Name] = sv
		return
	}
	if stv := env.evalStructSlice(rhs); len(stv) > 0 {
		env.structSliceVals[id.Name] = stv
	}
}

func (c *checker) checkStmt(stmt ast.Stmt, env *scopeEnv) {
	if stmt == nil {
		return
	}
	switch s := stmt.(type) {
	case *ast.BlockStmt:
		c.checkBlock(s, env.clone())
	case *ast.DeclStmt:
		if gd, ok := s.Decl.(*ast.GenDecl); ok {
			for _, spec := range gd.Specs {
				vs, ok := spec.(*ast.ValueSpec)
				if !ok {
					continue
				}
				for _, val := range vs.Values {
					c.inspectExpr(val, env)
				}
				for i, name := range vs.Names {
					if i >= len(vs.Values) {
						continue
					}
					if gd.Tok == token.CONST {
						if v, ok := evalConstExpr(vs.Values[i], env.consts); ok {
							env.consts[name.Name] = v
						}
					} else {
						c.recordBinding(name, vs.Values[i], env)
					}
				}
			}
		}
	case *ast.AssignStmt:
		for _, rhs := range s.Rhs {
			c.inspectExpr(rhs, env)
		}
		for _, lhs := range s.Lhs {
			c.inspectExpr(lhs, env)
		}
		if len(s.Lhs) == len(s.Rhs) {
			for i := range s.Lhs {
				c.recordBinding(s.Lhs[i], s.Rhs[i], env)
			}
		}
	case *ast.ExprStmt:
		c.inspectExpr(s.X, env)
	case *ast.ReturnStmt:
		for _, r := range s.Results {
			c.inspectExpr(r, env)
		}
	case *ast.DeferStmt:
		c.inspectExpr(s.Call, env)
	case *ast.GoStmt:
		c.inspectExpr(s.Call, env)
	case *ast.SendStmt:
		c.inspectExpr(s.Chan, env)
		c.inspectExpr(s.Value, env)
	case *ast.IncDecStmt:
		c.inspectExpr(s.X, env)
	case *ast.IfStmt:
		sub := env.clone()
		c.checkStmt(s.Init, sub)
		c.inspectExpr(s.Cond, sub)
		c.checkBlock(s.Body, sub.clone())
		c.checkStmt(s.Else, sub.clone())
	case *ast.ForStmt:
		sub := env.clone()
		c.checkStmt(s.Init, sub)
		c.inspectExpr(s.Cond, sub)
		c.checkStmt(s.Post, sub)
		c.checkBlock(s.Body, sub)
	case *ast.RangeStmt:
		c.inspectExpr(s.X, env)
		sub := env.clone()
		if valID, ok := s.Value.(*ast.Ident); ok && valID.Name != "_" {
			if ints := env.evalIntSlice(s.X); len(ints) > 0 {
				sub.intVals[valID.Name] = ints
			} else if recs := env.evalStructSlice(s.X); len(recs) > 0 {
				fields := make(map[string][]int64)
				for _, rec := range recs {
					for fk, fv := range rec {
						fields[fk] = append(fields[fk], fv)
					}
				}
				sub.structItemVals[valID.Name] = fields
			}
		}
		c.checkBlock(s.Body, sub)
	case *ast.SwitchStmt:
		sub := env.clone()
		c.checkStmt(s.Init, sub)
		c.inspectExpr(s.Tag, sub)
		c.checkBlock(s.Body, sub)
	case *ast.TypeSwitchStmt:
		sub := env.clone()
		c.checkStmt(s.Init, sub)
		c.checkStmt(s.Assign, sub)
		c.checkBlock(s.Body, sub)
	case *ast.SelectStmt:
		c.checkBlock(s.Body, env.clone())
	case *ast.CaseClause:
		for _, expr := range s.List {
			c.inspectExpr(expr, env)
		}
		sub := env.clone()
		for _, st := range s.Body {
			c.checkStmt(st, sub)
		}
	case *ast.CommClause:
		sub := env.clone()
		c.checkStmt(s.Comm, sub)
		for _, st := range s.Body {
			c.checkStmt(st, sub)
		}
	case *ast.LabeledStmt:
		c.checkStmt(s.Stmt, env)
	}
}

func (c *checker) checkBlock(block *ast.BlockStmt, env *scopeEnv) {
	if block == nil {
		return
	}
	for _, stmt := range block.List {
		c.checkStmt(stmt, env)
	}
}

// CheckFile parses src as Go (named relPath relative to module root) and returns every signal-safety violation.
func CheckFile(relPath string, src []byte) ([]Violation, error) {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, relPath, src, 0)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", relPath, err)
	}
	norm := strings.TrimPrefix(filepath.ToSlash(filepath.Clean(relPath)), "./")
	c := &checker{
		fset:          fset,
		relPath:       norm,
		normPath:      norm,
		isSignalOwner: norm == "internal/proc/signal.go",
		isMainCmd:     norm == "cmd/zn/main.go",
		isProcPkg:     file.Name != nil && file.Name.Name == "proc" && strings.HasPrefix(norm, "internal/proc/"),
		isTestFile:    strings.HasSuffix(norm, "_test.go"),
		imp:           collectImports(file),
	}
	topConsts := collectTopConsts(file)

	for _, decl := range file.Decls {
		switch d := decl.(type) {
		case *ast.GenDecl:
			env := newScopeEnv(topConsts)
			for _, spec := range d.Specs {
				if vs, ok := spec.(*ast.ValueSpec); ok {
					for _, val := range vs.Values {
						c.inspectExpr(val, env)
					}
				}
			}
		case *ast.FuncDecl:
			if d.Body != nil {
				c.checkBlock(d.Body, newScopeEnv(topConsts))
			}
		}
	}

	sort.Slice(c.violations, func(i, j int) bool {
		if c.violations[i].File != c.violations[j].File {
			return c.violations[i].File < c.violations[j].File
		}
		if c.violations[i].Line != c.violations[j].Line {
			return c.violations[i].Line < c.violations[j].Line
		}
		if c.violations[i].Rule != c.violations[j].Rule {
			return c.violations[i].Rule < c.violations[j].Rule
		}
		return c.violations[i].Message < c.violations[j].Message
	})
	return c.violations, nil
}

// CheckDir walks every *.go file (production and *_test.go) under root (skipping testdata and hidden dirs) and returns all sorted violations.
func CheckDir(root string) ([]Violation, error) {
	var all []Violation
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			name := d.Name()
			if path != root && (name == "testdata" || strings.HasPrefix(name, ".")) {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(d.Name(), ".go") {
			return nil
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		src, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		vs, err := CheckFile(filepath.ToSlash(rel), src)
		if err != nil {
			return err
		}
		all = append(all, vs...)
		return nil
	})
	if err != nil {
		return nil, err
	}
	sort.Slice(all, func(i, j int) bool {
		if all[i].File != all[j].File {
			return all[i].File < all[j].File
		}
		if all[i].Line != all[j].Line {
			return all[i].Line < all[j].Line
		}
		if all[i].Rule != all[j].Rule {
			return all[i].Rule < all[j].Rule
		}
		return all[i].Message < all[j].Message
	})
	return all, nil
}
