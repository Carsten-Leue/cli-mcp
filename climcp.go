// Package climcp provides functions to convert urfave/cli commands into MCP
// (Model Context Protocol) tools using the official MCP Go SDK.
package climcp

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/google/jsonschema-go/jsonschema"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/urfave/cli/v3"
)

// CommandToTool converts a [cli.Command] into an [mcp.Tool] with an
// automatically derived JSON Schema for its input based on the command's flags.
//
// The returned tool uses the command's Name as the tool name and its Usage
// (or Description) as the tool description.
func CommandToTool(cmd *cli.Command) *mcp.Tool {
	return &mcp.Tool{
		Name:        cmd.Name,
		Description: toolDescription(cmd),
		InputSchema: flagsToSchema(cmd.Flags),
	}
}

// CommandToToolHandler converts a [cli.Command] into an [mcp.ToolHandler] that,
// when invoked, constructs a synthetic CLI invocation from the MCP call
// arguments and runs the command's Action.
func CommandToToolHandler(cmd *cli.Command) mcp.ToolHandler {
	return func(ctx context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		args, err := buildArgs(cmd, req.Params.Arguments)
		if err != nil {
			return errorResult(fmt.Sprintf("invalid arguments: %v", err)), nil
		}

		runner := &cli.Command{
			Name:   cmd.Name,
			Flags:  cmd.Flags,
			Action: cmd.Action,
		}

		// Build os-style args: [appname, --flag1, val1, ...]
		osArgs := append([]string{cmd.Name}, args...)

		if err := runner.Run(ctx, osArgs); err != nil {
			return errorResult(err.Error()), nil
		}

		return &mcp.CallToolResult{
			Content: []mcp.Content{
				&mcp.TextContent{Text: "ok"},
			},
		}, nil
	}
}

// ActionHandlerFunc is the signature for a custom action that receives typed
// arguments extracted from the MCP request and returns a result string.
type ActionHandlerFunc func(ctx context.Context, cmd *cli.Command) (string, error)

// CommandToToolHandlerWithResult is like [CommandToToolHandler] but uses
// an [ActionHandlerFunc] that returns text output to be sent back via the
// MCP result.
func CommandToToolHandlerWithResult(cmd *cli.Command, action ActionHandlerFunc) mcp.ToolHandler {
	return func(ctx context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		args, err := buildArgs(cmd, req.Params.Arguments)
		if err != nil {
			return errorResult(fmt.Sprintf("invalid arguments: %v", err)), nil
		}

		var result string
		runner := &cli.Command{
			Name:  cmd.Name,
			Flags: cmd.Flags,
			Action: func(ctx context.Context, c *cli.Command) error {
				res, err := action(ctx, c)
				if err != nil {
					return err
				}
				result = res
				return nil
			},
		}

		osArgs := append([]string{cmd.Name}, args...)
		if err := runner.Run(ctx, osArgs); err != nil {
			return errorResult(err.Error()), nil
		}

		return &mcp.CallToolResult{
			Content: []mcp.Content{
				&mcp.TextContent{Text: result},
			},
		}, nil
	}
}

// AddCommandTool is a convenience function that converts a [cli.Command] into
// an MCP tool and registers it on the given server with the command's own
// Action as the handler.
func AddCommandTool(server *mcp.Server, cmd *cli.Command) {
	tool := CommandToTool(cmd)
	handler := CommandToToolHandler(cmd)
	server.AddTool(tool, handler)
}

// ---------- internal helpers ----------

func toolDescription(cmd *cli.Command) string {
	if cmd.Usage != "" {
		return cmd.Usage
	}
	return cmd.Description
}

// flagsToSchema builds a JSON Schema from a slice of [cli.Flag].
func flagsToSchema(flags []cli.Flag) *jsonschema.Schema {
	props := make(map[string]*jsonschema.Schema, len(flags))
	var required []string
	var order []string

	for _, f := range flags {
		name := flagName(f)
		if name == "" || name == "help" {
			continue
		}

		s := flagToProperty(f)
		if s == nil {
			continue
		}

		props[name] = s
		order = append(order, name)

		if rf, ok := f.(cli.RequiredFlag); ok && rf.IsRequired() {
			required = append(required, name)
		}
	}

	schema := &jsonschema.Schema{
		Type:          "object",
		Properties:    props,
		PropertyOrder: order,
	}
	if len(required) > 0 {
		schema.Required = required
	}
	return schema
}

// flagName returns the primary name of a flag.
func flagName(f cli.Flag) string {
	names := f.Names()
	if len(names) == 0 {
		return ""
	}
	// Return the longest name (primary), which is conventionally the first.
	return names[0]
}

// flagToProperty converts a single [cli.Flag] into a JSON Schema property.
func flagToProperty(f cli.Flag) *jsonschema.Schema {
	switch ft := f.(type) {
	case *cli.StringFlag:
		return &jsonschema.Schema{
			Type:        "string",
			Description: ft.Usage,
			Default:     defaultJSON(ft.Value),
		}
	case *cli.IntFlag:
		return &jsonschema.Schema{
			Type:        "integer",
			Description: ft.Usage,
			Default:     defaultJSON(ft.Value),
		}
	case *cli.Int64Flag:
		return &jsonschema.Schema{
			Type:        "integer",
			Description: ft.Usage,
			Default:     defaultJSON(ft.Value),
		}
	case *cli.UintFlag:
		return &jsonschema.Schema{
			Type:        "integer",
			Description: ft.Usage,
			Default:     defaultJSON(ft.Value),
		}
	case *cli.Uint64Flag:
		return &jsonschema.Schema{
			Type:        "integer",
			Description: ft.Usage,
			Default:     defaultJSON(ft.Value),
		}
	case *cli.FloatFlag: // FloatFlag and Float64Flag are the same type in v3
		return &jsonschema.Schema{
			Type:        "number",
			Description: ft.Usage,
		}
	case *cli.BoolFlag:
		return &jsonschema.Schema{
			Type:        "boolean",
			Description: ft.Usage,
		}
	case *cli.DurationFlag:
		return &jsonschema.Schema{
			Type:        "string",
			Description: ft.Usage,
		}
	case *cli.StringSliceFlag:
		return &jsonschema.Schema{
			Type:        "array",
			Description: ft.Usage,
			Items:       &jsonschema.Schema{Type: "string"},
		}
	case *cli.IntSliceFlag:
		return &jsonschema.Schema{
			Type:        "array",
			Description: ft.Usage,
			Items:       &jsonschema.Schema{Type: "integer"},
		}
	case *cli.Int64SliceFlag:
		return &jsonschema.Schema{
			Type:        "array",
			Description: ft.Usage,
			Items:       &jsonschema.Schema{Type: "integer"},
		}
	case *cli.FloatSliceFlag: // FloatSliceFlag and Float64SliceFlag are the same type in v3
		return &jsonschema.Schema{
			Type:        "array",
			Description: ft.Usage,
			Items:       &jsonschema.Schema{Type: "number"},
		}
	default:
		// Unsupported flag type; fall back to string.
		desc := ""
		if df, ok := f.(cli.DocGenerationFlag); ok {
			desc = df.GetUsage()
		}
		return &jsonschema.Schema{
			Type:        "string",
			Description: desc,
		}
	}
}

// defaultJSON returns the JSON-encoded default value, or nil if zero.
func defaultJSON(v any) json.RawMessage {
	switch val := v.(type) {
	case string:
		if val == "" {
			return nil
		}
	case int:
		if val == 0 {
			return nil
		}
	case int64:
		if val == 0 {
			return nil
		}
	case uint:
		if val == 0 {
			return nil
		}
	case uint64:
		if val == 0 {
			return nil
		}
	}
	b, err := json.Marshal(v)
	if err != nil {
		return nil
	}
	return b
}

// buildArgs converts MCP JSON arguments into CLI-style flag arguments.
func buildArgs(cmd *cli.Command, raw json.RawMessage) ([]string, error) {
	if len(raw) == 0 {
		return nil, nil
	}

	var m map[string]json.RawMessage
	if err := json.Unmarshal(raw, &m); err != nil {
		return nil, fmt.Errorf("arguments must be a JSON object: %w", err)
	}

	flagMap := makeFlagMap(cmd.Flags)
	var args []string

	for key, val := range m {
		f, ok := flagMap[key]
		if !ok {
			continue // skip unknown flags
		}

		strs, err := jsonValueToStrings(f, val)
		if err != nil {
			return nil, fmt.Errorf("flag %q: %w", key, err)
		}

		flagArg := "--" + key
		for _, s := range strs {
			args = append(args, flagArg, s)
		}
	}

	return args, nil
}

// makeFlagMap builds a lookup from flag name to flag.
func makeFlagMap(flags []cli.Flag) map[string]cli.Flag {
	m := make(map[string]cli.Flag, len(flags))
	for _, f := range flags {
		for _, name := range f.Names() {
			m[name] = f
		}
	}
	return m
}

// isSliceFlag reports whether f is one of the slice flag types.
func isSliceFlag(f cli.Flag) bool {
	switch f.(type) {
	case *cli.StringSliceFlag, *cli.IntSliceFlag, *cli.Int64SliceFlag,
		*cli.FloatSliceFlag, // Float64SliceFlag is the same type
		*cli.UintSliceFlag, *cli.Uint64SliceFlag:
		return true
	default:
		return false
	}
}

// jsonValueToStrings converts a JSON value into string arguments appropriate
// for the given flag type.
func jsonValueToStrings(f cli.Flag, raw json.RawMessage) ([]string, error) {
	switch f.(type) {
	case *cli.BoolFlag:
		var v bool
		if err := json.Unmarshal(raw, &v); err != nil {
			return nil, err
		}
		if v {
			return []string{"true"}, nil
		}
		return []string{"false"}, nil

	default:
		if isSliceFlag(f) {
			var arr []json.RawMessage
			if err := json.Unmarshal(raw, &arr); err != nil {
				return nil, err
			}
			strs := make([]string, 0, len(arr))
			for _, elem := range arr {
				var s string
				// Try string first, then fall back to raw representation.
				if err := json.Unmarshal(elem, &s); err != nil {
					s = string(elem)
				}
				strs = append(strs, s)
			}
			return strs, nil
		}

		// Scalar: unmarshal to native type, then stringify.
		var s string
		if err := json.Unmarshal(raw, &s); err != nil {
			// Not a string — use the raw JSON literal (works for ints, floats).
			s = string(raw)
		}
		return []string{s}, nil
	}
}

func errorResult(msg string) *mcp.CallToolResult {
	return &mcp.CallToolResult{
		Content: []mcp.Content{
			&mcp.TextContent{Text: msg},
		},
		IsError: true,
	}
}
