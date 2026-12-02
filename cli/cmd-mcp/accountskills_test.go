package cmdmcp

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/cyril-fl/tide/v2/cli/cmd-mcp/skills"
	"github.com/cyril-fl/tide/v2/cli/services/apiclient"
	"github.com/cyril-fl/tide/v2/core/domain"
	skillsext "github.com/modelcontextprotocol/go-sdk/extensions/skills"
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

// TestSkills lists and gets the skills by the Skills extension and reads them as resources: the shipped ones, the
// account's in the Advanced plan only, an unknown one refused, and a read-only token given the shipped skills that read.
func TestSkills(t *testing.T) {
	ctx := context.Background()
	agent := connect(t)
	listed := func(session *mcp.ClientSession) []string {
		var uris []string
		for skill, err := range skillsext.List(ctx, session, nil, nil) {
			if err != nil {
				t.Fatal(err)
			}
			uris = append(uris, skill.URI)
		}
		return uris
	}
	read := func(uri string) (string, error) {
		result, err := agent.ReadResource(ctx, &mcp.ReadResourceParams{URI: uri})
		if err != nil {
			return "", err
		}
		return result.Contents[0].Text, nil
	}

	call(t, agent, "save_skill", map[string]any{"name": "recipes", "description": "Format: my recipes", "content": "# Recipes"}, nil)
	shipped, _ := skills.List(false)
	uris := listed(agent)
	if len(uris) != len(shipped)+1 || !slices.Contains(uris, "skill://tide/search/SKILL.md") || !slices.Contains(uris, "skill://recipes/SKILL.md") {
		t.Errorf("skills/list = %v, want the %d shipped and recipes", uris, len(shipped))
	}
	for _, uri := range []string{"skill://tide/search/SKILL.md", "skill://recipes/SKILL.md"} {
		got, err := skillsext.Get(ctx, agent, &skillsext.GetSkillParams{URI: uri})
		if err != nil {
			t.Fatalf("skills/get %s: %v", uri, err)
		}
		text, err := read(uri)
		if err != nil {
			t.Fatalf("read %s: %v", uri, err)
		}
		if err := skillsext.VerifySkillMD(got.Skill, []byte(text)); err != nil {
			t.Errorf("%s: %v", uri, err)
		}
	}
	if text, _ := read("skill://recipes/SKILL.md"); text != "---\ndescription: 'Format: my recipes'\nname: recipes\n---\n\n# Recipes" {
		t.Errorf("account recipes = %q", text)
	}
	for _, uri := range []string{"skill://other/SKILL.md", "skill://tide/other/SKILL.md"} {
		if _, err := read(uri); err == nil {
			t.Errorf("read %s, want not found", uri)
		}
		if _, err := skillsext.Get(ctx, agent, &skillsext.GetSkillParams{URI: uri}); err == nil {
			t.Errorf("skills/get %s, want unknown", uri)
		}
	}

	client, err := apiclient.Read().Client()
	if err != nil {
		t.Fatal(err)
	}
	readOnly, _ := skills.List(true)
	if uris := listed(serve(t, client, true)); len(uris) != len(readOnly) {
		t.Errorf("read-only skills/list = %v, want the %d shipped that read", uris, len(readOnly))
	}
	pro := domain.Plans[1]
	if _, err := apiclient.Decode[apiclient.DomainUser](client.PatchApiMe(ctx, apiclient.EdituserInput{Plan: &pro})); err != nil {
		t.Fatal(err)
	}
	if uris := listed(agent); len(uris) != len(shipped) {
		t.Errorf("skills/list outside Advanced = %v, want the shipped only", uris)
	}
}
