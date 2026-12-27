package handler

import (
	"github.com/strelov1/freehire/internal/engage/changehook"
	"github.com/strelov1/freehire/internal/engage/companyfeedback"
	"github.com/strelov1/freehire/internal/engage/processreport"
	"github.com/strelov1/freehire/internal/engage/webhooknotify"
	"github.com/strelov1/freehire/internal/ingest/boardresolve"
	"github.com/strelov1/freehire/internal/ingest/contribution"
	"github.com/strelov1/freehire/internal/platform/db"
)

type communitySurface struct {
	votesH                *voteHandlers
	companyWatchH         *companyWatchHandlers
	communityH            *communityHandlers
	companyProcessReportH *companyProcessReportHandlers
	companyFeedbackH      *companyFeedbackHandlers
	contributionSvc       *contribution.Service
	reportsH              *reportHandlers
	ghostReportsH         *ghostReportHandlers
	savedSearchH          *savedSearchHandlers
	subscriptionH         *subscriptionHandlers
	webhookH              *webhookHandlers
	changeWebhookH        *changeWebhookHandlers
}

func newCommunitySurface(queries *db.Queries, cfg Config) communitySurface {
	communityH := newCommunityHandlers(queries)
	return communitySurface{
		votesH:                newVoteHandlers(queries, cfg.Pool),
		companyWatchH:         newCompanyWatchHandlers(queries),
		communityH:            communityH,
		companyProcessReportH: newCompanyProcessReportHandlers(processreport.New(queries, cfg.Pool)),
		companyFeedbackH:      newCompanyFeedbackHandlers(companyfeedback.New(queries, cfg.Pool, communityPersonas{svc: communityH.community})),
		contributionSvc:       contribution.New(contribution.NewQueriesRepository(queries), boardresolve.New()),
		reportsH:              newReportHandlers(queries),
		ghostReportsH:         newGhostReportHandlers(queries),
		savedSearchH:          newSavedSearchHandlers(queries),
		subscriptionH:         newSubscriptionHandlers(queries),
		webhookH:              newWebhookHandlers(queries, webhooknotify.NewNotifier()),
		changeWebhookH:        newChangeWebhookHandlers(queries, changehook.NewSender()),
	}
}
