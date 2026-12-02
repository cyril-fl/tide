package cmdmcp

import (
	"context"
	"slices"
	"strings"

	"github.com/cyril-fl/tide/cli/cmd-mcp/skills"
	"github.com/cyril-fl/tide/cli/services/apiclient"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"gopkg.in/yaml.v3"
)

const accountSkillURI = "skill://{name}/SKILL.md"

// addSkillResources serves each SKILL.md as a resource at the URI of the Skills over MCP extension (SEP-2640): the
// shipped ones under skill://tide/, the account's under skill://<name>/. The extension's skills/list and skills/get
// only point at these resources.
// TODO: skills/list and skills/get wait for a go-sdk release with extensions/skills (on main only after v1.9.0), then
// skills.AddHandlers over the same URIs (#300).
func addSkillResources(server *mcp.Server, client *apiclient.ClientWithResponses, readOnly bool) {
	shipped, err := skills.List(readOnly)
	if err != nil {
		panic(err) // the embedded files, which skills.TestList checks: a bad one never builds a release
	}
	for _, skill := range shipped {
		uri := "skill://tide/" + skill.Name + "/SKILL.md"
		server.AddResource(&mcp.Resource{URI: uri, Name: skill.Name, Description: skill.Description, MIMEType: "text/markdown"},
			func(context.Context, *mcp.ReadResourceRequest) (*mcp.ReadResourceResult, error) {
				return markdown(uri, skill.Content), nil
			})
	}
	if readOnly { // an account's skill is not marked read-only: it may ask for writes
		return
	}
	server.AddResourceTemplate(&mcp.ResourceTemplate{URITemplate: accountSkillURI, Name: "account skill", Description: "An agent skill of the account; the skills tool names them.", MIMEType: "text/markdown"},
		func(ctx context.Context, req *mcp.ReadResourceRequest) (*mcp.ReadResourceResult, error) {
			uri := req.Params.URI
			name := strings.TrimSuffix(strings.TrimPrefix(uri, "skill://"), "/SKILL.md")
			list, err := apiclient.Skills(ctx, client)
			if err != nil {
				return nil, err
			}
			i := slices.IndexFunc(list, func(s apiclient.DomainSkill) bool { return s.Name == name })
			if i < 0 {
				return nil, mcp.ResourceNotFoundError(uri)
			}
			return markdown(uri, skillMD(list[i])), nil
		})
}

// skillMD writes an account's skill as a SKILL.md, its name and description in the frontmatter.
func skillMD(skill apiclient.DomainSkill) string {
	front, _ := yaml.Marshal(map[string]string{"name": skill.Name, "description": skill.Description}) // strings always marshal
	return "---\n" + string(front) + "---\n\n" + skill.Content
}

func markdown(uri, text string) *mcp.ReadResourceResult {
	return &mcp.ReadResourceResult{Contents: []*mcp.ResourceContents{{URI: uri, MIMEType: "text/markdown", Text: text}}}
}
