package core

import (
	"context"
	"maps"
	"regexp"
	"slices"
	"strings"

	"github.com/DIGYSKY/virtualfleet/internal/store"
)

const maxLinks = 8 // as many as the networks that a container can also be on

var prefixPattern = regexp.MustCompile(`^[A-Z][A-Z0-9_]{0,39}$`)

// AppLinkRequest links an app to one of the catalog, by name.
type AppLinkRequest struct {
	App    string
	Prefix string
	User   string // of a database, instead of its main one
}

// AppLink is an app that another one uses, and the variables that come from it.
type AppLink struct {
	App    string
	Prefix string
	User   string
	Names  []string
}

// setLinks replaces the links of an app, when there is something to replace.
func (s *Service) setLinks(ctx context.Context, a *store.App, list *[]AppLinkRequest) error {
	if list == nil {
		return nil
	}
	a.Config.Links = nil
	if len(*list) == 0 {
		return nil
	}
	if a.Config.Script != "" {
		return invalid("%q runs in VMs, which cannot be on the network of another app: publish that app with an entrypoint instead", a.Name)
	}
	if len(*list) > maxLinks {
		return invalid("too many links: %d at most", maxLinks)
	}
	from := map[string]string{} // the app that gives each variable
	apps, err := s.store.Apps(ctx)
	if err != nil {
		return err
	}
	for _, req := range *list {
		target, err := s.findApp(ctx, req.App)
		if err != nil {
			return err
		}
		switch {
		case target.ProjectID != a.ProjectID:
			return invalid("%q is in the project %q: an app is only linked to those of its own project", target.Name, target.Project)
		case target.Config.Serves != nil:
			return invalid("%q was made for a preview, and goes away with it", target.Name)
		case len(stagedBy(target.ID, apps)) > 0:
			return invalid("%q holds the staging data of the previews, which write in it: an app cannot use it too", target.Name)
		case target.Config.Template == "":
			return invalid("%q does not come from the catalog: there is nothing to receive from it", target.Name)
		case req.Prefix != "" && !prefixPattern.MatchString(req.Prefix):
			return invalid("invalid prefix %q: use capitals, digits and underscores, such as STATS_", req.Prefix)
		}
		values, err := linkValues(target, req.Prefix)
		if err != nil {
			return err
		}
		if len(values) == 0 {
			return invalid("%q gives nothing to other apps", target.Name)
		}
		for name := range values {
			if other, twice := from[name]; twice {
				return invalid("%s and %s both give %s: add a prefix to one of them", other, target.Name, name)
			}
			from[name] = target.Name
		}
		if _, err := s.linkedAs(ctx, target, req.User); err != nil {
			return err
		}
		a.Config.Links = append(a.Config.Links, store.AppLink{AppID: target.ID, Prefix: req.Prefix, User: req.User})
	}
	return nil
}

// checkUnlinked refuses to take away an app that others use.
func (s *Service) checkUnlinked(ctx context.Context, a store.App) error {
	list, err := s.store.Apps(ctx)
	if err != nil {
		return err
	}
	if by := stagedBy(a.ID, list); len(by) > 0 {
		return invalid("%q holds the staging data of the previews of %s: choose another way to fill them first", a.Name, strings.Join(by, ", "))
	}
	if by := usersOf(a, list); len(by) > 0 {
		return invalid("%q is used by %s: take away the link first", a.Name, strings.Join(by, ", "))
	}
	return nil
}

func usersOf(a store.App, list []store.App) []string {
	var out []string
	for _, o := range list {
		if slices.ContainsFunc(o.Config.Links, func(l store.AppLink) bool { return l.AppID == a.ID }) {
			out = append(out, o.Name)
		}
	}
	return out
}

func (s *Service) describeLinks(one *App, a store.App, list []store.App) {
	if one.Template = a.Config.Template; one.Template != "" {
		one.Line, one.UsedBy = a.Config.Branch, usersOf(a, list)
	}
	for _, l := range a.Config.Links {
		i := slices.IndexFunc(list, func(o store.App) bool { return o.ID == l.AppID })
		if i < 0 {
			continue
		}
		link := AppLink{App: list[i].Name, Prefix: l.Prefix, User: l.User}
		if values, err := linkValues(list[i], l.Prefix); err == nil {
			link.Names = slices.Sorted(maps.Keys(values))
		}
		one.Links = append(one.Links, link)
	}
}
