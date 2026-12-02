package cmdmcp

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/cyril-fl/tide/v2/cli/cmd-mcp/skills"
	"github.com/cyril-fl/tide/v2/cli/services/apiclient"
	skillsext "github.com/modelcontextprotocol/go-sdk/extensions/skills"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"gopkg.in/yaml.v3"
)

const accountSkillURI = "skill://{name}/SKILL.md"

// skillFile is a SKILL.md served: Tide's under skill://tide/, the account's under skill://<name>/.
type skillFile struct {
	uri, name, description, content string
	frontmatter                     skillsext.Frontmatter // whole, as a client checks the SKILL.md against it
}

// addSkills serves the skills by the Skills over MCP extension (SEP-2640): skills/list and skills/get name them, and
// each SKILL.md is a resource, read as one by clients without the extension. A read-only token gets only the shipped
// skills that read: an account's skill is not marked, it may ask for writes.
// TODO: the go-sdk is pinned to a commit of main, extensions/skills being in no release yet: take the release that has
// it (#304).
func addSkills(server *mcp.Server, client *apiclient.ClientWithResponses, readOnly bool) {
	shipped := shippedSkills(readOnly)
	for _, file := range shipped {
		server.AddResource(&mcp.Resource{URI: file.uri, Name: file.name, Description: file.description, MIMEType: "text/markdown"},
			func(context.Context, *mcp.ReadResourceRequest) (*mcp.ReadResourceResult, error) {
				return markdown(file.uri, file.content), nil
			})
	}
	catalog := func(ctx context.Context) ([]skillFile, error) {
		if readOnly {
			return shipped, nil
		}
		account, err := accountSkills(ctx, client)
		return append(slices.Clone(shipped), account...), err
	}
	find := func(ctx context.Context, uri string) (*skillFile, error) {
		files, err := catalog(ctx)
		i := slices.IndexFunc(files, func(f skillFile) bool { return f.uri == uri })
		if err != nil || i < 0 {
			return nil, err
		}
		return &files[i], nil
	}
	if !readOnly {
		server.AddResourceTemplate(&mcp.ResourceTemplate{URITemplate: accountSkillURI, Name: "account skill", Description: "An agent skill of the account.", MIMEType: "text/markdown"},
			func(ctx context.Context, req *mcp.ReadResourceRequest) (*mcp.ReadResourceResult, error) {
				file, err := find(ctx, req.Params.URI)
				switch {
				case err != nil:
					return nil, err
				case file == nil:
					return nil, mcp.ResourceNotFoundError(req.Params.URI)
				}
				return markdown(file.uri, file.content), nil
			})
	}
	err := skillsext.AddHandlers(server, &skillsext.Handlers{
		List: func(ctx context.Context, _ *skillsext.ListSkillsRequest) (*skillsext.ListSkillsResult, error) {
			files, err := catalog(ctx)
			entries := make([]*skillsext.Skill, len(files))
			for i, file := range files {
				entries[i] = file.entry()
			}
			return &skillsext.ListSkillsResult{Skills: entries}, err
		},
		Get: func(ctx context.Context, req *skillsext.GetSkillRequest) (*skillsext.GetSkillResult, error) {
			file, err := find(ctx, req.Params.URI)
			if file == nil { // unknown: AddHandlers answers invalid params
				return nil, err
			}
			return &skillsext.GetSkillResult{Skill: file.entry()}, nil
		},
	}, nil)
	if err != nil {
		panic(err) // only for a nil server or handler
	}
}

// shippedSkills reads the skills shipped with Tide.
func shippedSkills(readOnly bool) []skillFile {
	list, err := skills.List(readOnly)
	if err != nil {
		panic(err) // the embedded files, which skills.TestList checks: a bad one never builds a release
	}
	files := make([]skillFile, len(list))
	for i, skill := range list {
		var front map[string]any // not a Frontmatter: yaml would give its nested maps that type, which the SDK refuses
		if err := yaml.Unmarshal([]byte(strings.SplitN(skill.Content, "---\n", 3)[1]), &front); err != nil {
			panic(err) // read once by skills.List already
		}
		files[i] = skillFile{"skill://tide/" + skill.Name + "/SKILL.md", skill.Name, skill.Description, skill.Content, skillsext.Frontmatter(front)}
	}
	return files
}

// accountSkills reads the account's skills as SKILL.md files, none outside the Advanced plan.
func accountSkills(ctx context.Context, client *apiclient.ClientWithResponses) ([]skillFile, error) {
	list, err := apiclient.Skills(ctx, client)
	if errors.Is(err, apiclient.ErrNoAdvanced) {
		return nil, nil
	}
	files := make([]skillFile, len(list))
	for i, skill := range list {
		front := skillsext.Frontmatter{"name": skill.Name, "description": skill.Description}
		yamlFront, _ := yaml.Marshal(front) // strings always marshal
		files[i] = skillFile{"skill://" + skill.Name + "/SKILL.md", skill.Name, skill.Description, "---\n" + string(yamlFront) + "---\n\n" + skill.Content, front}
	}
	return files, err
}

// entry is the file as skills/list and skills/get announce it, with the digest and size a client checks it by.
func (f skillFile) entry() *skillsext.Skill {
	return &skillsext.Skill{
		URI:         f.uri,
		Frontmatter: f.frontmatter,
		Resources: skillsext.StaticResources(&skillsext.Resource{
			URI: f.uri, Digest: fmt.Sprintf("sha256:%x", sha256.Sum256([]byte(f.content))), Size: int64(len(f.content)),
		}),
	}
}

func markdown(uri, text string) *mcp.ReadResourceResult {
	return &mcp.ReadResourceResult{Contents: []*mcp.ResourceContents{{URI: uri, MIMEType: "text/markdown", Text: text}}}
}
