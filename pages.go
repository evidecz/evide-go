package evide

import (
	"context"
	"iter"
)

// Auto-pagination: every list (x-pagination in the reference) has an
// iterator beside its one-page call. It walks the list from the given
// params (newest first) page by page, following nextCursor until the last
// page, and stops at the first error, which it yields:
//
//	for doc, err := range c.Documents(ctx, evide.ListParams{Brand: "bookitive"}) {
//		if err != nil { return err }
//		…
//	}
//
// Breaking out of the loop stops fetching. Limit sets the page size, not
// the total.

// paginate yields the items of every page that fetch returns for cursor,
// starting at the given cursor.
func paginate[T any](ctx context.Context, cursor string, fetch func(ctx context.Context, cursor string) ([]T, string, error)) iter.Seq2[T, error] {
	return func(yield func(T, error) bool) {
		for {
			items, next, err := fetch(ctx, cursor)
			if err != nil {
				var zero T
				yield(zero, err)
				return
			}
			for _, it := range items {
				if !yield(it, nil) {
					return
				}
			}
			if next == "" || next == cursor {
				return
			}
			cursor = next
		}
	}
}

// Documents iterates over ListDocuments.
func (c *Client) Documents(ctx context.Context, p ListParams) iter.Seq2[Document, error] {
	return paginate(ctx, p.Cursor, func(ctx context.Context, cursor string) ([]Document, string, error) {
		p.Cursor = cursor
		page, err := c.ListDocuments(ctx, p)
		if err != nil {
			return nil, "", err
		}
		return page.Documents, page.NextCursor, nil
	})
}

// EETSales iterates over ListEETSales.
func (c *Client) EETSales(ctx context.Context, p EETSalesParams) iter.Seq2[EETSale, error] {
	return paginate(ctx, p.Cursor, func(ctx context.Context, cursor string) ([]EETSale, string, error) {
		p.Cursor = cursor
		page, err := c.ListEETSales(ctx, p)
		if err != nil {
			return nil, "", err
		}
		return page.Sales, page.NextCursor, nil
	})
}

// WebhookEndpoints iterates over ListWebhookEndpoints.
func (c *Client) WebhookEndpoints(ctx context.Context, p PageParams) iter.Seq2[WebhookEndpoint, error] {
	return paginate(ctx, p.Cursor, func(ctx context.Context, cursor string) ([]WebhookEndpoint, string, error) {
		p.Cursor = cursor
		page, err := c.ListWebhookEndpoints(ctx, p)
		if err != nil {
			return nil, "", err
		}
		return page.Endpoints, page.NextCursor, nil
	})
}

// WebhookDeliveries iterates over ListWebhookDeliveries.
func (c *Client) WebhookDeliveries(ctx context.Context, endpointID string, p PageParams) iter.Seq2[WebhookDelivery, error] {
	return paginate(ctx, p.Cursor, func(ctx context.Context, cursor string) ([]WebhookDelivery, string, error) {
		p.Cursor = cursor
		page, err := c.ListWebhookDeliveries(ctx, endpointID, p)
		if err != nil {
			return nil, "", err
		}
		return page.Deliveries, page.NextCursor, nil
	})
}

// Events iterates over ListEvents: the feed from p, newest first. To catch
// up, overlap Since by a minute, collect the pages and process them oldest
// first, deduplicating on the event's ID.
//
//	for ev, err := range c.Events(ctx, client.EventsParams{Since: lastSeen.Add(-time.Minute)}) {
//		if err != nil { return err }
//		…
//	}
func (c *Client) Events(ctx context.Context, p EventsParams) iter.Seq2[Event, error] {
	return paginate(ctx, p.Cursor, func(ctx context.Context, cursor string) ([]Event, string, error) {
		p.Cursor = cursor
		page, err := c.ListEvents(ctx, p)
		if err != nil {
			return nil, "", err
		}
		return page.Events, page.NextCursor, nil
	})
}

// AuditRecords iterates over ListAuditRecords.
func (c *Client) AuditRecords(ctx context.Context, p PageParams) iter.Seq2[AuditRecord, error] {
	return paginate(ctx, p.Cursor, func(ctx context.Context, cursor string) ([]AuditRecord, string, error) {
		p.Cursor = cursor
		page, err := c.ListAuditRecords(ctx, p)
		if err != nil {
			return nil, "", err
		}
		return page.List, page.NextCursor, nil
	})
}
