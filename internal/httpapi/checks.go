package httpapi

import (
	"context"

	"github.com/mihashiradev/kazami/internal/service/checks"
)

func (a *api) checkList(ctx context.Context, c *call, _ orgPath) (list[checks.Check], error) {
	items, err := a.Checks.List(ctx, c.org)
	return list[checks.Check]{items}, err
}

func (a *api) checkOne(ctx context.Context, c *call, in orgItemPath) (checks.Check, error) {
	return a.Checks.Get(ctx, c.org, in.ID)
}

type checkIn struct {
	orgPath
	checks.Input
}

func (a *api) createCheck(ctx context.Context, c *call, in checkIn) (checks.Check, error) {
	return a.Checks.Create(ctx, c.who, c.org, in.Input)
}

func (a *api) tryCheck(ctx context.Context, c *call, in checkIn) (checks.Tried, error) {
	return a.Checks.Try(ctx, c.who, c.org, in.Input)
}

type updateCheckIn struct {
	orgItemPath
	ifMatch
	checks.Input
}

func (a *api) updateCheck(ctx context.Context, c *call, in updateCheckIn) (checks.Check, error) {
	return a.Checks.Update(ctx, c.who, c.org, in.IfMatch, in.ID, in.Input)
}

func (a *api) removeCheck(ctx context.Context, c *call, in orgItemPath) (empty, error) {
	return empty{}, a.Checks.Remove(ctx, c.who, c.org, in.ID)
}

func (a *api) statusPages(ctx context.Context, c *call, _ orgPath) (list[checks.Page], error) {
	items, err := a.Checks.Pages(ctx, c.org)
	return list[checks.Page]{items}, err
}

type statusPageIn struct {
	orgPath
	checks.PageInput
}

func (a *api) createStatusPage(ctx context.Context, c *call, in statusPageIn) (checks.Page, error) {
	return a.Checks.CreatePage(ctx, c.who, c.org, in.PageInput)
}

type updateStatusPageIn struct {
	orgItemPath
	ifMatch
	checks.PageInput
}

func (a *api) updateStatusPage(ctx context.Context, c *call, in updateStatusPageIn) (checks.Page, error) {
	return a.Checks.UpdatePage(ctx, c.who, c.org, in.IfMatch, in.ID, in.PageInput)
}

func (a *api) removeStatusPage(ctx context.Context, c *call, in orgItemPath) (empty, error) {
	return empty{}, a.Checks.RemovePage(ctx, c.who, c.org, in.ID)
}

type statusPath struct {
	Slug string `path:"slug" json:"-"`
}

func (a *api) publicStatus(ctx context.Context, _ *call, in statusPath) (checks.PublicPage, error) {
	return a.Checks.Public(ctx, in.Slug)
}
