package climcp

import (
	"context"
	"encoding/json"
	"fmt"
	"testing"

	"github.com/google/jsonschema-go/jsonschema"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/urfave/cli/v3"
)

// inputSchema is a test helper that extracts the *jsonschema.Schema from a tool.
func inputSchema(t *testing.T, tool *mcp.Tool) *jsonschema.Schema {
	t.Helper()
	s, ok := tool.InputSchema.(*jsonschema.Schema)
	if !ok {
		t.Fatalf("InputSchema is %T, want *jsonschema.Schema", tool.InputSchema)
	}
	return s
}

func TestCommandToTool_BasicFields(t *testing.T) {
	cmd := &cli.Command{
		Name:  "greet",
		Usage: "Greet a person",
		Flags: []cli.Flag{
			&cli.StringFlag{Name: "name", Usage: "Person to greet", Required: true},
			&cli.IntFlag{Name: "times", Usage: "Number of greetings", Value: 1},
		},
	}

	tool := CommandToTool(cmd)

	if tool.Name != "greet" {
		t.Errorf("Name = %q, want %q", tool.Name, "greet")
	}
	if tool.Description != "Greet a person" {
		t.Errorf("Description = %q, want %q", tool.Description, "Greet a person")
	}

	schema := inputSchema(t, tool)
	if schema.Type != "object" {
		t.Errorf("Type = %q, want %q", schema.Type, "object")
	}
	if len(schema.Properties) != 2 {
		t.Fatalf("Properties count = %d, want 2", len(schema.Properties))
	}

	nameProp, ok := schema.Properties["name"]
	if !ok {
		t.Fatal("missing property 'name'")
	}
	if nameProp.Type != "string" {
		t.Errorf("name.Type = %q, want %q", nameProp.Type, "string")
	}
	if nameProp.Description != "Person to greet" {
		t.Errorf("name.Description = %q, want %q", nameProp.Description, "Person to greet")
	}

	timesProp, ok := schema.Properties["times"]
	if !ok {
		t.Fatal("missing property 'times'")
	}
	if timesProp.Type != "integer" {
		t.Errorf("times.Type = %q, want %q", timesProp.Type, "integer")
	}

	if len(schema.Required) != 1 || schema.Required[0] != "name" {
		t.Errorf("Required = %v, want [name]", schema.Required)
	}
}

func TestCommandToTool_DescriptionFallback(t *testing.T) {
	cmd := &cli.Command{
		Name:        "deploy",
		Description: "Deploy the application to production",
	}

	tool := CommandToTool(cmd)
	if tool.Description != "Deploy the application to production" {
		t.Errorf("Description = %q, want fallback to Description field", tool.Description)
	}
}

func TestCommandToTool_AllFlagTypes(t *testing.T) {
	cmd := &cli.Command{
		Name:  "all-flags",
		Usage: "Test all flag types",
		Flags: []cli.Flag{
			&cli.StringFlag{Name: "str", Usage: "a string"},
			&cli.IntFlag{Name: "i", Usage: "an int"},
			&cli.Int64Flag{Name: "i64", Usage: "an int64"},
			&cli.UintFlag{Name: "u", Usage: "a uint"},
			&cli.Uint64Flag{Name: "u64", Usage: "a uint64"},
			&cli.FloatFlag{Name: "f", Usage: "a float"},
			&cli.BoolFlag{Name: "b", Usage: "a bool"},
			&cli.DurationFlag{Name: "d", Usage: "a duration"},
			&cli.StringSliceFlag{Name: "ss", Usage: "string slice"},
			&cli.IntSliceFlag{Name: "is", Usage: "int slice"},
			&cli.FloatSliceFlag{Name: "fs", Usage: "float slice"},
		},
	}

	tool := CommandToTool(cmd)
	schema := inputSchema(t, tool)

	expected := map[string]string{
		"str": "string",
		"i":   "integer",
		"i64": "integer",
		"u":   "integer",
		"u64": "integer",
		"f":   "number",
		"b":   "boolean",
		"d":   "string",
		"ss":  "array",
		"is":  "array",
		"fs":  "array",
	}

	for name, wantType := range expected {
		prop, ok := schema.Properties[name]
		if !ok {
			t.Errorf("missing property %q", name)
			continue
		}
		if prop.Type != wantType {
			t.Errorf("%s.Type = %q, want %q", name, prop.Type, wantType)
		}
	}
}

func TestCommandToTool_ArrayItemTypes(t *testing.T) {
	cmd := &cli.Command{
		Name: "arrays",
		Flags: []cli.Flag{
			&cli.StringSliceFlag{Name: "tags"},
			&cli.IntSliceFlag{Name: "ids"},
			&cli.FloatSliceFlag{Name: "scores"},
		},
	}

	tool := CommandToTool(cmd)
	schema := inputSchema(t, tool)

	cases := map[string]string{
		"tags":   "string",
		"ids":    "integer",
		"scores": "number",
	}

	for name, wantItemType := range cases {
		prop := schema.Properties[name]
		if prop == nil {
			t.Errorf("missing property %q", name)
			continue
		}
		if prop.Items == nil {
			t.Errorf("%s.Items is nil", name)
			continue
		}
		if prop.Items.Type != wantItemType {
			t.Errorf("%s.Items.Type = %q, want %q", name, prop.Items.Type, wantItemType)
		}
	}
}

func TestCommandToTool_HelpFlagExcluded(t *testing.T) {
	cmd := &cli.Command{
		Name: "test",
		Flags: []cli.Flag{
			&cli.BoolFlag{Name: "help", Usage: "show help"},
			&cli.StringFlag{Name: "name", Usage: "a name"},
		},
	}

	tool := CommandToTool(cmd)
	schema := inputSchema(t, tool)

	if _, ok := schema.Properties["help"]; ok {
		t.Error("help flag should be excluded from schema")
	}
	if _, ok := schema.Properties["name"]; !ok {
		t.Error("name flag should be in schema")
	}
}

func TestCommandToToolHandler(t *testing.T) {
	var captured string
	cmd := &cli.Command{
		Name:  "echo",
		Usage: "Echo a message",
		Flags: []cli.Flag{
			&cli.StringFlag{Name: "message", Usage: "The message", Required: true},
		},
		Action: func(ctx context.Context, cmd *cli.Command) error {
			captured = cmd.String("message")
			return nil
		},
	}

	handler := CommandToToolHandler(cmd)
	args, _ := json.Marshal(map[string]string{"message": "hello"})

	result, err := handler(context.Background(), &mcp.CallToolRequest{
		Params: &mcp.CallToolParamsRaw{
			Name:      "echo",
			Arguments: args,
		},
	})

	if err != nil {
		t.Fatalf("handler error: %v", err)
	}
	if result.IsError {
		t.Fatalf("result is error: %v", result.Content)
	}
	if captured != "hello" {
		t.Errorf("captured = %q, want %q", captured, "hello")
	}
}

func TestCommandToToolHandler_BoolFlag(t *testing.T) {
	var verbose bool
	cmd := &cli.Command{
		Name: "run",
		Flags: []cli.Flag{
			&cli.BoolFlag{Name: "verbose", Usage: "Enable verbose mode"},
		},
		Action: func(ctx context.Context, cmd *cli.Command) error {
			verbose = cmd.Bool("verbose")
			return nil
		},
	}

	handler := CommandToToolHandler(cmd)
	args, _ := json.Marshal(map[string]bool{"verbose": true})

	result, err := handler(context.Background(), &mcp.CallToolRequest{
		Params: &mcp.CallToolParamsRaw{
			Name:      "run",
			Arguments: args,
		},
	})

	if err != nil {
		t.Fatalf("handler error: %v", err)
	}
	if result.IsError {
		t.Fatalf("result is error")
	}
	if !verbose {
		t.Error("verbose should be true")
	}
}

func TestCommandToToolHandler_IntFlag(t *testing.T) {
	var count int
	cmd := &cli.Command{
		Name: "repeat",
		Flags: []cli.Flag{
			&cli.IntFlag{Name: "count", Usage: "Repetitions"},
		},
		Action: func(ctx context.Context, cmd *cli.Command) error {
			count = cmd.Int("count")
			return nil
		},
	}

	handler := CommandToToolHandler(cmd)
	args, _ := json.Marshal(map[string]int{"count": 42})

	result, err := handler(context.Background(), &mcp.CallToolRequest{
		Params: &mcp.CallToolParamsRaw{
			Name:      "repeat",
			Arguments: args,
		},
	})

	if err != nil {
		t.Fatalf("handler error: %v", err)
	}
	if result.IsError {
		t.Fatalf("result is error")
	}
	if count != 42 {
		t.Errorf("count = %d, want 42", count)
	}
}

func TestCommandToToolHandler_SliceFlag(t *testing.T) {
	var tags []string
	cmd := &cli.Command{
		Name: "tag",
		Flags: []cli.Flag{
			&cli.StringSliceFlag{Name: "tag", Usage: "Tags to apply"},
		},
		Action: func(ctx context.Context, cmd *cli.Command) error {
			tags = cmd.StringSlice("tag")
			return nil
		},
	}

	handler := CommandToToolHandler(cmd)
	args, _ := json.Marshal(map[string][]string{"tag": {"a", "b", "c"}})

	result, err := handler(context.Background(), &mcp.CallToolRequest{
		Params: &mcp.CallToolParamsRaw{
			Name:      "tag",
			Arguments: args,
		},
	})

	if err != nil {
		t.Fatalf("handler error: %v", err)
	}
	if result.IsError {
		t.Fatalf("result is error")
	}
	if len(tags) != 3 || tags[0] != "a" || tags[1] != "b" || tags[2] != "c" {
		t.Errorf("tags = %v, want [a b c]", tags)
	}
}

func TestCommandToToolHandler_ActionError(t *testing.T) {
	cmd := &cli.Command{
		Name: "fail",
		Action: func(ctx context.Context, cmd *cli.Command) error {
			return fmt.Errorf("something went wrong")
		},
	}

	handler := CommandToToolHandler(cmd)

	result, err := handler(context.Background(), &mcp.CallToolRequest{
		Params: &mcp.CallToolParamsRaw{
			Name:      "fail",
			Arguments: nil,
		},
	})

	if err != nil {
		t.Fatalf("handler should not return Go error: %v", err)
	}
	if !result.IsError {
		t.Error("result.IsError should be true")
	}
}

func TestCommandToToolHandlerWithResult(t *testing.T) {
	cmd := &cli.Command{
		Name: "compute",
		Flags: []cli.Flag{
			&cli.IntFlag{Name: "x"},
			&cli.IntFlag{Name: "y"},
		},
	}

	action := func(ctx context.Context, cmd *cli.Command) (string, error) {
		x := cmd.Int("x")
		y := cmd.Int("y")
		return fmt.Sprintf("%d", x+y), nil
	}

	handler := CommandToToolHandlerWithResult(cmd, action)
	args, _ := json.Marshal(map[string]int{"x": 3, "y": 7})

	result, err := handler(context.Background(), &mcp.CallToolRequest{
		Params: &mcp.CallToolParamsRaw{
			Name:      "compute",
			Arguments: args,
		},
	})

	if err != nil {
		t.Fatalf("handler error: %v", err)
	}
	if result.IsError {
		t.Fatal("result is error")
	}
	if len(result.Content) != 1 {
		t.Fatalf("Content length = %d, want 1", len(result.Content))
	}
	tc, ok := result.Content[0].(*mcp.TextContent)
	if !ok {
		t.Fatalf("Content[0] is %T, want *mcp.TextContent", result.Content[0])
	}
	if tc.Text != "10" {
		t.Errorf("Text = %q, want %q", tc.Text, "10")
	}
}

func TestAddCommandTool(t *testing.T) {
	cmd := &cli.Command{
		Name:  "ping",
		Usage: "Ping the server",
		Action: func(ctx context.Context, cmd *cli.Command) error {
			return nil
		},
	}

	server := mcp.NewServer(&mcp.Implementation{
		Name:    "test-server",
		Version: "v0.0.1",
	}, nil)

	// Should not panic.
	AddCommandTool(server, cmd)
}

func TestBuildArgs_EmptyArguments(t *testing.T) {
	cmd := &cli.Command{
		Name:  "test",
		Flags: []cli.Flag{&cli.StringFlag{Name: "name"}},
	}

	args, err := buildArgs(cmd, nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(args) != 0 {
		t.Errorf("args = %v, want empty", args)
	}
}

func TestBuildArgs_InvalidJSON(t *testing.T) {
	cmd := &cli.Command{
		Name:  "test",
		Flags: []cli.Flag{&cli.StringFlag{Name: "name"}},
	}

	_, err := buildArgs(cmd, json.RawMessage(`not json`))
	if err == nil {
		t.Error("expected error for invalid JSON")
	}
}

func TestFlagsToSchema_NoFlags(t *testing.T) {
	schema := flagsToSchema(nil)
	if schema.Type != "object" {
		t.Errorf("Type = %q, want %q", schema.Type, "object")
	}
	if len(schema.Properties) != 0 {
		t.Errorf("Properties = %v, want empty", schema.Properties)
	}
}

func TestDefaultJSON(t *testing.T) {
	// Zero values return nil.
	if defaultJSON("") != nil {
		t.Error("empty string should return nil")
	}
	if defaultJSON(0) != nil {
		t.Error("zero int should return nil")
	}

	// Non-zero values get JSON encoded.
	got := defaultJSON("hello")
	if string(got) != `"hello"` {
		t.Errorf("defaultJSON(\"hello\") = %s, want %q", got, `"hello"`)
	}
	got = defaultJSON(42)
	if string(got) != `42` {
		t.Errorf("defaultJSON(42) = %s, want 42", got)
	}
}
