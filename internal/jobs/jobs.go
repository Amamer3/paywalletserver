package jobs

import (
	"context"
	"log"
	"time"

	"github.com/robfig/cron/v3"

	"paywallet/internal/admin"
	"paywallet/internal/notify"
	"paywallet/internal/store"
	"paywallet/internal/transfer"
)

type Runner struct {
	cron     *cron.Cron
	store    *store.Store
	transfer *transfer.Service
	admin    *admin.Service
	notify   *notify.Notifier
}

func New(st *store.Store, tr *transfer.Service, ad *admin.Service, n *notify.Notifier) *Runner {
	return &Runner{
		cron:     cron.New(),
		store:    st,
		transfer: tr,
		admin:    ad,
		notify:   n,
	}
}

func (r *Runner) Start() {
	_, _ = r.cron.AddFunc("*/10 * * * *", func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		defer cancel()
		cutoff := time.Now().Add(-15 * time.Minute)
		stuck, err := r.store.ListStuckTransfers(ctx, cutoff)
		if err != nil {
			log.Printf("Pending transfers job failed: %v", err)
			return
		}
		for _, tr := range stuck {
			if err := r.transfer.FinalizeFromPaystack(ctx, tr, false); err != nil {
				log.Printf("finalize transfer %s: %v", tr.ID, err)
			}
		}
	})
	_, _ = r.cron.AddFunc("0 2 * * *", func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		defer cancel()
		if err := r.admin.RunReconciliation(ctx); err != nil {
			log.Printf("Reconciliation job failed: %v", err)
			r.notify.AdminAlert("Reconciliation job error: " + err.Error())
		}
	})
	r.cron.Start()
}

func (r *Runner) Stop() {
	ctx := r.cron.Stop()
	<-ctx.Done()
}
