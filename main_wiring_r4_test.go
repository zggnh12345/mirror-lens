package main

import (
	"go/ast"
	"go/parser"
	"go/token"
	"testing"
)

func TestMainInjectsAllowFakeIPEverywhere(t *testing.T) {
	file, err := parser.ParseFile(token.NewFileSet(), "main.go", nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	callName := func(call *ast.CallExpr) string {
		if fn, ok := call.Fun.(*ast.SelectorExpr); ok {
			if id, ok := fn.X.(*ast.Ident); ok {
				return id.Name + "." + fn.Sel.Name
			}
		}
		return ""
	}
	isConfigFlag := func(expr ast.Expr) bool {
		flag, ok := expr.(*ast.SelectorExpr)
		if !ok || flag.Sel.Name != "AllowFakeIP" {
			return false
		}
		security, ok := flag.X.(*ast.SelectorExpr)
		if !ok || security.Sel.Name != "Security" {
			return false
		}
		cfg, ok := security.X.(*ast.Ident)
		return ok && cfg.Name == "cfg"
	}
	checkGuard := func(expr ast.Expr, label string) {
		t.Helper()
		call, ok := expr.(*ast.CallExpr)
		if !ok || callName(call) != "safehttp.New" || len(call.Args) != 1 {
			t.Fatalf("%s must construct its explicit safehttp Guard", label)
		}
		opts, ok := call.Args[0].(*ast.CompositeLit)
		if !ok {
			t.Fatalf("%s must pass explicit safehttp.Options", label)
		}
		found := false
		for _, elt := range opts.Elts {
			kv, ok := elt.(*ast.KeyValueExpr)
			if !ok {
				continue
			}
			key, ok := kv.Key.(*ast.Ident)
			if ok && key.Name == "AllowFakeIP" {
				found = true
				if !isConfigFlag(kv.Value) {
					t.Errorf("%s.AllowFakeIP must receive cfg.Security.AllowFakeIP, not a constant or another field", label)
				}
			}
		}
		if !found {
			t.Errorf("%s missing AllowFakeIP option", label)
		}
	}
	counts := map[string]int{}
	gatewayFields := map[string]int{}
	ast.Inspect(file, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		name := callName(call)
		switch name {
		case "probe.ConfigureWithFakeIP":
			counts[name]++
			if len(call.Args) != 3 || !isConfigFlag(call.Args[1]) {
				t.Error("probe.ConfigureWithFakeIP argument 2 must be cfg.Security.AllowFakeIP")
			}
		case "discover.Configure":
			counts[name]++
			if len(call.Args) != 2 || !isConfigFlag(call.Args[0]) {
				t.Error("discover.Configure argument 1 must be cfg.Security.AllowFakeIP")
			}
		case "safehttp.New":
			counts[name]++
			checkGuard(call, "safehttp.New")
		case "gateway.New":
			counts[name]++
			if len(call.Args) != 2 {
				t.Error("gateway.New must receive explicit Options")
				break
			}
			opts, ok := call.Args[1].(*ast.CompositeLit)
			if !ok {
				t.Error("gateway.New Options must be explicit for Guard/TokenGuard wiring")
				break
			}
			for _, elt := range opts.Elts {
				kv, ok := elt.(*ast.KeyValueExpr)
				if !ok {
					continue
				}
				key, ok := kv.Key.(*ast.Ident)
				if ok && (key.Name == "Guard" || key.Name == "TokenGuard") {
					gatewayFields[key.Name]++
					checkGuard(kv.Value, "gateway.Options."+key.Name)
				}
			}
		}
		return true
	})
	for _, name := range []string{"probe.ConfigureWithFakeIP", "discover.Configure", "safehttp.New", "gateway.New"} {
		if counts[name] == 0 {
			t.Errorf("main.go missing %s", name)
		}
	}
	for _, field := range []string{"Guard", "TokenGuard"} {
		if gatewayFields[field] == 0 {
			t.Errorf("gateway.Options missing explicit %s with cfg.Security.AllowFakeIP", field)
		}
	}
}

// 无感换源开关必须由 main.go 从 cfg.Parallel.SeamlessSwitch 传入 gateway.Options，
// 不允许常量或其它字段替代。
func TestMainWiresSeamlessSwitch(t *testing.T) {
	file, err := parser.ParseFile(token.NewFileSet(), "main.go", nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	isSeamlessCfg := func(expr ast.Expr) bool {
		sel, ok := expr.(*ast.SelectorExpr)
		if !ok || sel.Sel.Name != "SeamlessSwitch" {
			return false
		}
		par, ok := sel.X.(*ast.SelectorExpr)
		if !ok || par.Sel.Name != "Parallel" {
			return false
		}
		cfg, ok := par.X.(*ast.Ident)
		return ok && cfg.Name == "cfg"
	}
	foundNew := false
	wired := false
	ast.Inspect(file, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		fn, ok := call.Fun.(*ast.SelectorExpr)
		if !ok || fn.Sel.Name != "New" {
			return true
		}
		id, ok := fn.X.(*ast.Ident)
		if !ok || id.Name != "gateway" || len(call.Args) != 2 {
			return true
		}
		foundNew = true
		opts, ok := call.Args[1].(*ast.CompositeLit)
		if !ok {
			t.Fatal("gateway.New Options must be explicit for SeamlessSwitch wiring")
		}
		for _, elt := range opts.Elts {
			kv, ok := elt.(*ast.KeyValueExpr)
			if !ok {
				continue
			}
			key, ok := kv.Key.(*ast.Ident)
			if ok && key.Name == "ZeroStallBlobHandoverEnabled" {
				if !isSeamlessCfg(kv.Value) {
					t.Error("gateway.Options.ZeroStallBlobHandoverEnabled must receive cfg.Parallel.SeamlessSwitch")
				} else {
					wired = true
				}
			}
		}
		return true
	})
	if !foundNew {
		t.Fatal("main.go missing gateway.New")
	}
	if !wired {
		t.Fatal("gateway.Options missing ZeroStallBlobHandoverEnabled wired from cfg.Parallel.SeamlessSwitch")
	}
}
