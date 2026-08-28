package api

import (
	"context"
	"hash/fnv"
	"sort"
	"strings"
	"time"

	"github.com/rootkit-lab/xvpn/server/internal/registrycatalog"
	"github.com/rootkit-lab/xvpn/server/internal/store"
)

const containerRegistryHost = "registry.corp.ihuull.com"

func (a *App) registryCatalogClient() *registrycatalog.Client {
	return registrycatalog.NewClient()
}

func containerPackageID(repo string) uint {
	h := fnv.New32a()
	_, _ = h.Write([]byte("container:" + repo))
	return uint(h.Sum32())
}

func containerVersionID(repo, tag string) uint {
	h := fnv.New32a()
	_, _ = h.Write([]byte("container:" + repo + ":" + tag))
	return uint(h.Sum32())
}

func (a *App) containerForgePackages(ctx context.Context, user store.User, filterRepo string) []forgePackageJSON {
	client := a.registryCatalogClient()
	repos, err := client.ListRepositories(ctx)
	if err != nil || len(repos) == 0 {
		return nil
	}
	filterRepo = strings.TrimSpace(strings.ToLower(filterRepo))
	out := make([]forgePackageJSON, 0, len(repos))
	for _, repo := range repos {
		repo = strings.ToLower(strings.TrimSpace(repo))
		if filterRepo != "" && repo != filterRepo {
			continue
		}
		org, slug, ok := strings.Cut(repo, "/")
		if !ok {
			continue
		}
		proj, found := a.findProject(org, slug)
		if !found || proj.ArchivedAt != nil || !a.canSeeProject(user, proj) {
			continue
		}
		tags, err := client.ListTags(ctx, repo)
		if err != nil || len(tags) == 0 {
			continue
		}
		sort.Strings(tags)
		latest := tags[len(tags)-1]
		for _, tag := range tags {
			if tag == "latest" {
				latest = tag
				break
			}
		}
		item := forgePackageJSON{
			ID:          containerPackageID(repo),
			ProjectSlug: repo,
			Kind:        store.ForgePackageKindContainer,
			Name:        slug,
			Latest:      latest,
			RegistryURL: "https://" + containerRegistryHost + "/" + repo,
			CanPublish:  a.canAccessProjectFiles(user, proj, true),
			Versions:    make([]forgePackageVersionJSON, 0, len(tags)),
		}
		for _, tag := range tags {
			item.Versions = append(item.Versions, forgePackageVersionJSON{
				ID:        containerVersionID(repo, tag),
				Version:   tag,
				Filename:  containerRegistryHost + "/" + repo + ":" + tag,
				CreatedAt: time.Time{},
			})
		}
		out = append(out, item)
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].ProjectSlug < out[j].ProjectSlug
	})
	return out
}

func mergeForgePackageItems(base, extra []forgePackageJSON) []forgePackageJSON {
	if len(extra) == 0 {
		return base
	}
	seen := map[string]struct{}{}
	for _, item := range base {
		if item.Kind == store.ForgePackageKindContainer {
			seen[item.ProjectSlug] = struct{}{}
		}
	}
	out := append([]forgePackageJSON{}, base...)
	for _, item := range extra {
		if _, ok := seen[item.ProjectSlug]; ok {
			continue
		}
		out = append(out, item)
	}
	return out
}
