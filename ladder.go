package main

import "context"

// LoopWorks: step 0, proves a check runs on the host at all.
// +check
func (m *YoarsWorkspace) LoopWorks(ctx context.Context) error {
	_, err := dag.Container().From("alpine:3.20").WithExec([]string{"true"}).Sync(ctx)
	return err
}
