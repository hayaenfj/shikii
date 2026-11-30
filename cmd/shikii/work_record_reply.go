package main

import (
	"strings"

	"github.com/hayaenfj/shikii/internal/notebook"
)

func finishWorkRecordReply(book notebook.Book, w *workState, req workRequest, session string, result *workResult, stampReview func() error) {
	if e := stampReview(); e != nil {
		result.Complete = false
		result.Errors = append(result.Errors, workItem{Kind: "context", Ref: "result-review", Error: e.Error()})
	}
	result.Reasoning = recordReasoningView(currentReasoningView(book, w.Reasoning))
	if req.Result != nil && req.Result.Ref != "" {
		pending := w.Reasoning.PendingResults[req.Result.Ref]
		if pending != nil {
			status := "saved-pending"
			if pending.Complete && result.Complete {
				status = "saved"
			}
			result.Storage = map[string]any{"status": status, "result_source": req.Result.Ref, "binding_source": pending.Source}
			if status != "saved" {
				result.NextAction = "Retry result with only the pending ref and actual evidence refs; do not repeat its original body."
			}
		}
		if pending == nil && w.Result != nil && w.Result.Ready && w.Result.Source == req.Result.Ref {
			workStorageState(w, result)
		}
	} else {
		workStorageState(w, result)
	}
	if result.ReviewComplete != nil && !*result.ReviewComplete {
		next := "The batch save and article review are separate. Read each procedure_reviews[].article (recover an omitted article using article_query), check its sources and conditions, then record maintenance:[{ref,reason}] with this receipt. Further pending articles follow in batches of two; an edit alone does not complete review."
		if len(result.ProcedureReviews) == 0 {
			next = "Article review remains incomplete. Resolve the reported maintenance error, then retry with this receipt."
		}
		if result.rereadLeft > 0 {
			// the pages that changed after they were read come first, and say what the general sentence says: it is not said twice
			result.NextAction = strings.TrimSpace(rereadNext(result.rereadLeft) + " " + result.NextAction)
		} else {
			if result.NextAction != "" {
				result.NextAction += " "
			}
			result.NextAction += next
		}
	}
	if result.gradeNext != "" && result.Complete {
		// only a whole record: one that is retried by its failed refs is not sent again whole
		if result.NextAction != "" {
			result.NextAction += " "
		}
		result.NextAction += result.gradeNext
	}
	if result.LessonsToAssess != nil {
		if result.NextAction != "" {
			result.NextAction += " "
		}
		result.NextAction += lessonsToAssessNext
	}
	if req.Result != nil && result.Complete {
		result.MissedSearches = recordedMissedSearches(book, w.At, missSession(session))
		tieMissedSearches(book, result.MissedSearches, w.Result, missSession(session))
	}
	limitSavedReviewArticles(req, result)
}

// A saved article is optional delivery, not optional review. Keep each review's
// identity and exact recovery query when its body does not fit the host reply.
func limitSavedReviewArticles(req workRequest, result *workResult) {
	budget := cliPrepareBytes
	if req.responseSize != nil {
		budget = 64 << 10
	}
	size := workPreparationSizer([]func(any) int{req.responseSize})
	for i := len(result.ProcedureReviews) - 1; i >= 0 && size(result)+1 > budget; i-- {
		review := &result.ProcedureReviews[i]
		if review.Article == nil {
			continue
		}
		review.Article = nil
		review.ArticleQuery = map[string]string{"operation": "query", "query": "lesson:" + review.PageID + "@" + review.Revision}
		review.NextAction = joinLines(review.NextAction, "Article text omitted to fit the response budget. Read article_query before recording this review; omitted text is unread.")
	}
}
