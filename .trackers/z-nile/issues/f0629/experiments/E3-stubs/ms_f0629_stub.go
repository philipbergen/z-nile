// Package modelstep: signature stub of f0629's B4 (prep check only); B3's fields are added to the real files by run.sh.
package modelstep

type ToolCall struct {
	Name  string
	Input map[string]string
}

func ToolCalls(raw string) []ToolCall { panic(0) }
