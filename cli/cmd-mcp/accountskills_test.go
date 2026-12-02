package cmdmcp

import (
	"context"
	"strings"
	"testing"

	"github.com/cyril-fl/tide/cli/cmd-mcp/skills"
	"github.com/cyril-fl/tide/cli/services/apiclient"
	"github.com/cyril-fl/tide/core/domain"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// TestSkillTools saves, lists and removes skills of the account through save_skill, the snippets apart,
// the server's checks surfacing, and refuses them all outside the Advanced plan.
func TestSkillTools(t *testing.T) {
	agent := connect(t)

	call(t, agent, "save_snippet", map[string]any{"name": "Book", "content": "# Book"}, nil)
	var saved apiclient.DomainSkill
	call(t, agent, "save_skill", map[string]any{"name": "recipes", "description": "Format my recipes", "content": "# Recipes"}, &saved)
	if saved.Name != "recipes" || saved.Description != "Format my recipes" || saved.Content != "# Recipes" {
		t.Errorf("save_skill = %+v", saved)
	}
	// A replace without description keeps the saved one.
	call(t, agent, "save_skill", map[string]any{"name": "recipes", "content": "# Recipes v2"}, &saved)
	var listed skillList
	call(t, agent, "skills", map[string]any{}, &listed)
	if len(listed.Skills) != 1 || listed.Skills[0].Description != "Format my recipes" || listed.Skills[0].Content != "# Recipes v2" || listed.Skills[0].CreatedAt == nil {
		t.Errorf("skills = %+v, want the replaced, dated skill", listed)
	}

	// A bad name, one shipped with Tide, a new one without description, an unknown one to delete: errors.
	for _, args := range []map[string]any{
		{"name": "My Recipes", "description": "x"},
		{"name": "search", "description": "x"},
		{"name": "other"},
		{"name": "other", "delete": true},
	} {
		if result, err := agent.CallTool(context.Background(), &mcp.CallToolParams{Name: "save_skill", Arguments: args}); err != nil || !result.IsError {
			t.Errorf("save_skill %v = %+v, %v; want an error", args, result, err)
		}
	}

	var removed apiclient.DomainSkill
	call(t, agent, "save_skill", map[string]any{"name": "recipes", "delete": true}, &removed)
	call(t, agent, "skills", map[string]any{}, &listed)
	var snippets snippetList
	call(t, agent, "snippets", map[string]any{}, &snippets)
	if removed.Content != "# Recipes v2" || len(listed.Skills) != 0 || len(snippets.Snippets) != 1 {
		t.Errorf("delete = %+v, then skills = %+v, snippets = %+v; want the skill gone, Book kept", removed, listed, snippets)
	}

	client, err := apiclient.Read().Client()
	if err != nil {
		t.Fatal(err)
	}
	pro := domain.Plans[1]
	if _, err := apiclient.Decode[apiclient.DomainUser](client.PatchApiMe(context.Background(), apiclient.EdituserInput{Plan: &pro})); err != nil {
		t.Fatal(err)
	}
	for name, args := range map[string]map[string]any{"skills": {}, "save_skill": {"name": "recipes", "description": "x"}} {
		result, err := agent.CallTool(context.Background(), &mcp.CallToolParams{Name: name, Arguments: args})
		if err != nil || !result.IsError || !strings.Contains(result.Content[0].(*mcp.TextContent).Text, "Advanced plan") {
			t.Errorf("%s outside Advanced = %+v, %v; want the Advanced plan error", name, result, err)
		}
	}
}

// TestSkillResources reads the shipped skills and the account's as resources, an unknown one refused, and gives a
// read-only token only the shipped skills that read.
func TestSkillResources(t *testing.T) {
	ctx := context.Background()
	agent := connect(t)
	read := func(uri string) (string, error) {
		result, err := agent.ReadResource(ctx, &mcp.ReadResourceParams{URI: uri})
		if err != nil {
			return "", err
		}
		return result.Contents[0].Text, nil
	}

	if text, err := read("skill://tide/search/SKILL.md"); err != nil || !strings.HasPrefix(text, "---\nname: search\n") {
		t.Errorf("shipped search = %q, %v", text, err)
	}
	call(t, agent, "save_skill", map[string]any{"name": "recipes", "description": "Format: my recipes", "content": "# Recipes"}, nil)
	if text, err := read("skill://recipes/SKILL.md"); err != nil || text != "---\ndescription: 'Format: my recipes'\nname: recipes\n---\n\n# Recipes" {
		t.Errorf("account recipes = %q, %v", text, err)
	}
	for _, uri := range []string{"skill://other/SKILL.md", "skill://tide/other/SKILL.md"} {
		if _, err := read(uri); err == nil {
			t.Errorf("%s read, want not found", uri)
		}
	}

	for _, readOnly := range []bool{false, true} {
		server := mcp.NewServer(&mcp.Implementation{Name: "notes"}, nil)
		addSkillResources(server, nil, readOnly)
		serverTransport, clientTransport := mcp.NewInMemoryTransports()
		session, err := server.Connect(ctx, serverTransport, nil)
		if err != nil {
			t.Fatal(err)
		}
		client, err := mcp.NewClient(&mcp.Implementation{Name: "test"}, nil).Connect(ctx, clientTransport, nil)
		if err != nil {
			t.Fatal(err)
		}
		resources, err := client.ListResources(ctx, nil)
		if err != nil {
			t.Fatal(err)
		}
		templates, err := client.ListResourceTemplates(ctx, nil)
		if err != nil {
			t.Fatal(err)
		}
		shipped, _ := skills.List(readOnly)
		if len(resources.Resources) != len(shipped) || (len(templates.ResourceTemplates) == 0) == !readOnly {
			t.Errorf("readOnly %v: %d resources, %d templates; want %d, the template only when not readOnly", readOnly, len(resources.Resources), len(templates.ResourceTemplates), len(shipped))
		}
		client.Close()
		session.Close()
	}
}
