package apiclient

import (
	"context"
	"errors"
	"fmt"
	"slices"
)

// errAccountStale is the text of edituser.ErrStale the API answers: the account changed since it was read.
const errAccountStale = "account settings changed elsewhere since they were read"

// ErrNoSnippet and ErrNoSkill are a snippet or skill name the account does not have.
var (
	ErrNoSnippet = errors.New("no snippet of that name")
	ErrNoSkill   = errors.New("no skill of that name")
	// ErrNoAdvanced is an account whose plan lacks agent skills.
	ErrNoAdvanced = errors.New("agent skills need the Advanced plan, which this account does not have")
)

// EditMe reads the account, has edit build the whole lists to save from it, and saves them through PATCH /api/me with
// the updated_at read: a write of the app or another client in between is read again and edit run over it, once.
func EditMe(ctx context.Context, client *ClientWithResponses, edit func(DomainUser) (EdituserInput, error)) (DomainUser, error) {
	for try := 0; ; try++ {
		me, err := Decode[DomainUser](client.GetApiMe(ctx))
		if err != nil {
			return me, err
		}
		input, err := edit(me)
		if err != nil {
			return me, err
		}
		input.UpdatedAt = &me.UpdatedAt
		me, err = Decode[DomainUser](client.PatchApiMe(ctx, input))
		if err == nil || err.Error() != errAccountStale || try > 0 {
			return me, err
		}
	}
}

// Snippets is the account's snippets, [] when it has none.
func Snippets(ctx context.Context, client *ClientWithResponses) ([]DomainSnippet, error) {
	me, err := Decode[DomainUser](client.GetApiMe(ctx))
	return append([]DomainSnippet{}, me.Snippets...), err
}

// SaveSnippet creates or replaces the snippet of that name, or deletes it, the others kept; it answers the snippet
// saved or deleted.
func SaveSnippet(ctx context.Context, client *ClientWithResponses, name, content string, remove bool) (DomainSnippet, error) {
	answer := DomainSnippet{Name: name, Content: content}
	_, err := EditMe(ctx, client, func(me DomainUser) (EdituserInput, error) {
		snippets, saved, err := saveByName(me.Snippets, answer, func(s DomainSnippet) string { return s.Name }, remove, ErrNoSnippet)
		answer = saved
		return EdituserInput{Snippets: &snippets}, err
	})
	return answer, err
}

// Skills is the account's agent skills, [] when it has none.
func Skills(ctx context.Context, client *ClientWithResponses) ([]DomainSkill, error) {
	me, err := Decode[DomainUser](client.GetApiMe(ctx))
	switch {
	case err != nil:
		return nil, err
	case !slices.Contains(me.Features, "skills"):
		return nil, ErrNoAdvanced
	}
	return append([]DomainSkill{}, me.Skills...), nil
}

// SaveSkill creates or replaces the agent skill of that name, or deletes it, the others kept; a replaced one keeps its
// description when none is given. It answers the skill saved or deleted.
func SaveSkill(ctx context.Context, client *ClientWithResponses, name, description, content string, remove bool) (DomainSkill, error) {
	answer := DomainSkill{Name: name, Description: description, Content: content}
	_, err := EditMe(ctx, client, func(me DomainUser) (EdituserInput, error) {
		if !slices.Contains(me.Features, "skills") {
			return EdituserInput{}, ErrNoAdvanced
		}
		item := answer
		if i := slices.IndexFunc(me.Skills, func(s DomainSkill) bool { return s.Name == name }); i >= 0 && item.Description == "" {
			item.Description = me.Skills[i].Description
		}
		skills, saved, err := saveByName(me.Skills, item, func(s DomainSkill) string { return s.Name }, remove, ErrNoSkill)
		answer = saved
		return EdituserInput{Skills: &skills}, err
	})
	return answer, err
}

// saveByName puts item in a copy of list in place of the one of its name, at the end when none has it, or removes
// that one when remove (notFound when none has it). It answers the list and the item saved or removed.
func saveByName[T any](list []T, item T, name func(T) string, remove bool, notFound error) ([]T, T, error) {
	list = slices.Clone(list)
	i := slices.IndexFunc(list, func(t T) bool { return name(t) == name(item) })
	switch {
	case remove && i < 0:
		return nil, item, fmt.Errorf("%w: %q", notFound, name(item))
	case remove:
		removed := list[i]
		return slices.Delete(list, i, i+1), removed, nil
	case i >= 0:
		list[i] = item
	default:
		list = append(list, item)
	}
	return list, item, nil
}
