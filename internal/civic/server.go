package civic

import (
	"context"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type Request struct {
	Question string   `json:"question" jsonschema:"Korean question or writing task"`
	Sources  []string `json:"sources,omitempty" jsonschema:"Reviewed public Markdown filenames from the results directory"`
	Skill    string   `json:"skill,omitempty" jsonschema:"Optional project research skill name"`
	Law      string   `json:"law,omitempty" jsonschema:"Korean statute name; requires article"`
	Article  string   `json:"article,omitempty" jsonschema:"Statute article number; requires law"`
}

type Response struct {
	Draft  string `json:"draft"`
	SHA256 string `json:"sha256"`
}

func Serve(ctx context.Context, draft mcp.ToolHandlerFor[Request, Response]) error {
	server := mcp.NewServer(&mcp.Implementation{Name: "civic", Version: "1"}, nil)
	mcp.AddTool(server, &mcp.Tool{Name: "draft", Description: "Run the Korean civic research team. Creates a local draft only. Never saves to the wiki or commits."}, draft)
	return server.Run(ctx, &mcp.StdioTransport{})
}
