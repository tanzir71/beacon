package app

import (
	"context"
	"errors"
	"runtime"
	"testing"
	"time"
)

func TestBundleTerminalStatusAllowsImmediateNextAdmission(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	jobs := &bundleJobs{ctx: ctx, sourceGate: make(chan struct{}, 1)}
	r := &Runtime{bundles: jobs}
	defer jobs.requests.Wait()
	for index := range 512 {
		job, err := jobs.admit(ctx, "export", "", func(context.Context, string, string) error {
			switch index % 3 {
			case 1:
				return errors.New("public finalization fixture")
			case 2:
				return context.Canceled
			}
			return nil
		})
		if err != nil {
			t.Fatal("terminal status left admission busy", index, err)
		}
		for {
			status, err := r.BundleJob(ctx, job.ID)
			if err != nil {
				t.Fatal(err)
			}
			if status.State != "running" && status.State != "canceling" {
				if want := []string{"completed", "failed", "canceled"}[index%3]; status.State != want {
					t.Fatal("terminal result changed", index, status.State, want)
				}
				break
			}
			runtime.Gosched()
		}
	}
}
