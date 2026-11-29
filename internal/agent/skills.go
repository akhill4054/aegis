package agent

import (
	"context"
	"embed"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"path"

	"google.golang.org/adk/v2/tool"
	"google.golang.org/adk/v2/tool/skilltoolset"
	"google.golang.org/adk/v2/tool/skilltoolset/skill"
)

//go:embed skills
var embeddedSkills embed.FS

// filteredSkillSource exposes only a selected subset of skills from a base Source.
type filteredSkillSource struct {
	base    skill.Source
	names   []string
	allowed map[string]struct{}
}

func (s *filteredSkillSource) ListFrontmatters(ctx context.Context) ([]*skill.Frontmatter, error) {
	frontmatters := make([]*skill.Frontmatter, 0, len(s.names))
	for _, name := range s.names {
		fm, err := s.base.LoadFrontmatter(ctx, name)
		if err != nil {
			return nil, fmt.Errorf("load skill %q frontmatter: %w", name, err)
		}
		frontmatters = append(frontmatters, fm)
	}
	return frontmatters, nil
}

func (s *filteredSkillSource) ListResources(ctx context.Context, name, subpath string) ([]string, error) {
	if _, ok := s.allowed[name]; !ok {
		return nil, skill.ErrSkillNotFound
	}
	return s.base.ListResources(ctx, name, subpath)
}

func (s *filteredSkillSource) LoadFrontmatter(ctx context.Context, name string) (*skill.Frontmatter, error) {
	if _, ok := s.allowed[name]; !ok {
		return nil, skill.ErrSkillNotFound
	}
	return s.base.LoadFrontmatter(ctx, name)
}

func (s *filteredSkillSource) LoadInstructions(ctx context.Context, name string) (string, error) {
	if _, ok := s.allowed[name]; !ok {
		return "", skill.ErrSkillNotFound
	}

	instructions, err := s.base.LoadInstructions(ctx, name)
	if err != nil {
		slog.Error("skill loading failed",
			"skill", name,
			"error", err,
		)
		return "", err
	}

	slog.Info("skill instructions loaded",
		"skill", name,
	)

	return instructions, nil
}

func (s *filteredSkillSource) LoadResource(ctx context.Context, name, resourcePath string) (io.ReadCloser, error) {
	if _, ok := s.allowed[name]; !ok {
		return nil, skill.ErrSkillNotFound
	}
	return s.base.LoadResource(ctx, name, resourcePath)
}

// newSkillToolsets creates a SkillToolset scoped to the given skill names from
// the embedded internal/agent/skills directory.
func newSkillToolsets(ctx context.Context, skillNames []string) ([]tool.Toolset, error) {
	if len(skillNames) == 0 {
		return nil, nil
	}

	subFS, err := fs.Sub(embeddedSkills, "skills")
	if err != nil {
		return nil, fmt.Errorf("open embedded skills directory: %w", err)
	}

	allowed := make(map[string]struct{}, len(skillNames))
	names := make([]string, 0, len(skillNames))
	for _, name := range skillNames {
		if _, exists := allowed[name]; exists {
			continue
		}
		if _, err := fs.Stat(subFS, path.Join(name, "SKILL.md")); err != nil {
			return nil, fmt.Errorf("skill %q not found: %w", name, err)
		}
		allowed[name] = struct{}{}
		names = append(names, name)
	}

	source := &filteredSkillSource{
		base:    skill.NewFileSystemSource(subFS),
		names:   names,
		allowed: allowed,
	}

	ts, err := skilltoolset.New(ctx, skilltoolset.Config{
		Source: source,
	})
	if err != nil {
		return nil, fmt.Errorf("create skill toolset: %w", err)
	}

	return []tool.Toolset{ts}, nil
}
