package cmdmcp

import (
	"context"

	"github.com/cyril-fl/tide/v2/cli/services/apiclient"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type skillArgs struct {
	Name        string `json:"name" jsonschema:"lowercase letters, digits and hyphens; one of that name is replaced"`
	Description string `json:"description,omitempty" jsonschema:"what it is for, kept on a replace when left out"`
	Content     string `json:"content,omitempty" jsonschema:"its instructions, in markdown"`
	Delete      bool   `json:"delete,omitempty" jsonschema:"remove the skill of that name instead"`
}

// skillList is the skills in an object, as MCP wants of a tool's output.
type skillList struct {
	Skills []apiclient.DomainSkill `json:"skills"`
}

// addAccountSkillTools gives the agent skills of the account (Advanced plan), apart from those shipped with Tide.
func addAccountSkillTools(server *mcp.Server, client *apiclient.ClientWithResponses, readOnly bool) {
	addTool(server, readOnly, &mcp.Tool{
		Name:        "skills",
		Annotations: reads(),
		Description: "List the account's own agent skills; Advanced plan.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, _ struct{}) (*mcp.CallToolResult, skillList, error) {
		skills, err := apiclient.Skills(ctx, client)
		return nil, skillList{skills}, err
	})

	addTool(server, readOnly, &mcp.Tool{
		Name:        "save_skill",
		Annotations: writes(true, true),
		Description: "Create, replace or delete an agent skill of the account by name, the others kept; Advanced plan.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, args skillArgs) (*mcp.CallToolResult, apiclient.DomainSkill, error) {
		skill, err := apiclient.SaveSkill(ctx, client, args.Name, args.Description, args.Content, args.Delete)
		return nil, skill, err
	})
}
