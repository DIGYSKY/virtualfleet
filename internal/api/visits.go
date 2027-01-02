package api

import (
	"net/http"

	apiv1 "github.com/DIGYSKY/virtualfleet/internal/api/v1"
	"github.com/DIGYSKY/virtualfleet/internal/core"
	"github.com/DIGYSKY/virtualfleet/internal/traffic"
	"github.com/DIGYSKY/virtualfleet/internal/visits"
)

func (h *handler) GetEntrypointVisits(w http.ResponseWriter, r *http.Request, name string, p apiv1.GetEntrypointVisitsParams) {
	v, err := h.service.Visits(r.Context(), name, visitPeriod(p.Period))
	if err != nil {
		h.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, apiv1.Visits{
		Counting: v.Counting, Full: v.Full, Since: optionalTime(v.Since), Total: toVisitCount(v.Total), Today: toVisitCount(v.Today), Apart: toVisitApart(v.Apart),
		Days: mapSlice(v.Days, func(d visits.Day) apiv1.VisitDay {
			return apiv1.VisitDay{Date: d.Date, Count: toVisitCount(d.Count), Apart: toVisitApart(d.Apart)}
		}),
		Countries: mapSlice(v.Countries, toVisitGroup), Cities: mapSlice(v.Cities, toVisitGroup), Providers: mapSlice(v.Providers, toVisitGroup),
		Pages: mapSlice(v.Pages, func(p visits.Page) apiv1.VisitedPage {
			return apiv1.VisitedPage{Path: p.Path, Count: toVisitCount(p.Count)}
		}),
		PagesSeen: v.PagesSeen, Visitors: mapSlice(v.Visitors, toVisitor),
		Latest: mapSlice(v.Latest, func(s visits.Seen) apiv1.VisitedView {
			return apiv1.VisitedView{Time: s.Time, Visitor: s.Mark, Place: toVisitPlace(s.Place), Path: s.Path}
		}),
		Places: apiv1.VisitPlaces{Wanted: v.Located, Month: v.Places.Month, Loading: v.Places.Loading, Failure: v.Places.Failure},
	})
}

func (h *handler) GetEntrypointVisitor(w http.ResponseWriter, r *http.Request, name, visitor string, p apiv1.GetEntrypointVisitorParams) {
	trail, err := h.service.VisitTrail(r.Context(), name, visitor, visitPeriod(p.Period))
	if err != nil {
		h.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, apiv1.VisitTrail{Visitor: toVisitor(trail.Visitor), More: trail.More, Steps: mapSlice(trail.Steps, func(s visits.Step) apiv1.VisitStep {
		return apiv1.VisitStep{Time: s.Time, Path: s.Path, Begins: s.Begins}
	})})
}

func (h *handler) EraseEntrypointVisits(w http.ResponseWriter, r *http.Request, name string, p apiv1.EraseEntrypointVisitsParams) {
	if p.DryRun {
		plan, err := h.service.PlanEraseVisits(r.Context(), name)
		h.answerPlan(w, plan, err)
		return
	}
	if err := h.service.EraseVisits(r.Context(), name); err != nil {
		h.fail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func visitPeriod(p apiv1.VisitSpan) core.VisitPeriod {
	if p == "" {
		p = apiv1.VisitMonth
	}
	return core.VisitPeriod(p)
}

func toVisitCount(c visits.Count) apiv1.VisitCount {
	return apiv1.VisitCount{Visitors: c.Visitors, Visits: c.Visits, Views: c.Views, In: c.In, Out: c.Out}
}

func toVisitApart(a traffic.Apart) apiv1.VisitApart {
	return apiv1.VisitApart{Robots: int64(a.Robots), Errors: int64(a.Errors), Files: int64(a.Files)} //nolint:gosec // they never get that far
}

func toVisitPlace(p traffic.Place) apiv1.VisitPlace {
	return apiv1.VisitPlace{Country: p.Country, City: p.City, Provider: p.Provider}
}

func toVisitGroup(g visits.Group) apiv1.VisitGroup {
	return apiv1.VisitGroup{Place: toVisitPlace(g.Place), Count: toVisitCount(g.Count)}
}

func toVisitor(v visits.Visitor) apiv1.Visitor {
	return apiv1.Visitor{Id: v.Mark, Place: toVisitPlace(v.Place), Count: toVisitCount(v.Count), FirstAt: v.First, LastAt: v.Last}
}
