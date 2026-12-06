package main

import (
	"crypto/tls"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"time"

	"github.com/stbmrg/noctra-ui/internal/update"
)

func rollbackCheck(args []string) error {
	fs := flag.NewFlagSet("rollback-check", flag.ContinueOnError)
	binary := fs.String("binary", "/usr/local/bin/noctra-ui", "new binary path")
	backup := fs.String("backup", "/usr/local/bin/noctra-ui.bak", "previous binary path")
	health := fs.String("health", "http://127.0.0.1:2096/healthz", "health check URL")
	statusFile := fs.String("status-file", "", "update status JSON path")
	runID := fs.String("run-id", "", "update run ID")
	if err := fs.Parse(args); err != nil {
		return err
	}
	status := update.Status{RunID: *runID}
	if *statusFile != "" {
		if old, err := update.Read(*statusFile); err == nil {
			status = old
			if *runID != "" {
				status.RunID = *runID
			}
		}
	}
	writeStatus := func(state, message string) {
		if *statusFile == "" {
			return
		}
		status.State = state
		status.Message = message
		status.FinishedAt = time.Now().Unix()
		_ = update.Write(*statusFile, status)
	}
	client := &http.Client{
		Timeout:   8 * time.Second,
		Transport: &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: true}}, // local service health check
	}
	healthy := false
	for i := 0; i < 8; i++ {
		time.Sleep(5 * time.Second)
		resp, err := client.Get(*health)
		if err == nil && resp.StatusCode == http.StatusOK {
			_ = resp.Body.Close()
			healthy = true
			break
		}
		if resp != nil {
			_ = resp.Body.Close()
		}
	}
	if healthy {
		writeStatus(update.StateSuccess, "healthy")
		return nil
	}
	if _, err := os.Stat(*backup); err != nil {
		writeStatus(update.StateFailed, "health check failed and backup is unavailable")
		return fmt.Errorf("health check failed and backup is unavailable: %w", err)
	}
	writeStatus(update.StateFailed, "health check failed; rolling back")
	in, err := os.Open(*backup)
	if err != nil {
		return err
	}
	tmp := *binary + ".rollback"
	out, err := os.OpenFile(tmp, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0755)
	if err != nil {
		_ = in.Close()
		return err
	}
	_, copyErr := io.Copy(out, in)
	_ = in.Close()
	closeErr := out.Close()
	if copyErr != nil {
		return copyErr
	}
	if closeErr != nil {
		return closeErr
	}
	if err := os.Rename(tmp, *binary); err != nil {
		return err
	}
	return exec.Command("systemctl", "restart", "noctra-ui").Run()
}
