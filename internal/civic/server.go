package civic

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type Request struct {
	Question string   `json:"question" jsonschema:"Korean question or writing task"`
	Sources  []string `json:"sources,omitempty" jsonschema:"Reviewed public Markdown filenames from the results directory"`
	Skill    string   `json:"skill,omitempty" jsonschema:"Optional project research skill name"`
	Law      string   `json:"law,omitempty" jsonschema:"Korean statute name; requires article"`
	Article  string   `json:"article,omitempty" jsonschema:"Statute article number; requires law"`
}

func (r Request) Validate() error {
	if strings.TrimSpace(r.Question) == "" || (r.Law == "") != (r.Article == "") {
		return errors.New("provide a question and pair law with article")
	}
	return nil
}

type Response struct {
	Draft  string `json:"draft"`
	SHA256 string `json:"sha256"`
}

func DecodeResponse(result *mcp.CallToolResult) (Response, error) {
	// The MCP client already decoded the JSON object.
	fields, _ := result.StructuredContent.(map[string]any)
	draft, _ := fields["draft"].(string)
	hash, _ := fields["sha256"].(string)
	if draft == "" || hash != Digest([]byte(draft)) {
		return Response{}, errors.New("missing civic draft or mismatched hash")
	}
	return Response{Draft: draft, SHA256: hash}, nil
}

func Digest(data []byte) string { return fmt.Sprintf("%x", sha256.Sum256(data)) }

func Serve(ctx context.Context, draft mcp.ToolHandlerFor[Request, Response]) error {
	server := mcp.NewServer(&mcp.Implementation{Name: "civic", Version: "1"}, nil)
	mcp.AddTool(server, &mcp.Tool{Name: "draft", Description: "Run the Korean civic research team. Creates a local draft only. Never saves to the wiki or commits."}, draft)
	return server.Run(ctx, &mcp.StdioTransport{})
}
