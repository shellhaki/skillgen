package main

import (
	"context"
	"fmt"
	"io"

	"github.com/shellhaki/skillgen/cli/internal/api"
	"github.com/shellhaki/skillgen/cli/internal/config"
	"github.com/shellhaki/skillgen/cli/internal/tag"
)

func runJobs(ctx context.Context, stdout, stderr io.Writer, args []string) error {
	fs := newFlagSet("jobs")
	var filterTag, filterStatus, cursor, registry, token string
	var asJSON bool
	fs.StringVar(&filterTag, "tag", "", "filter by skill tag")
	fs.StringVar(&filterStatus, "status", "", "filter by job status")
	fs.StringVar(&cursor, "cursor", "", "paging cursor from a previous list")
	fs.StringVar(&registry, "registry", "", "registry base URL")
	fs.StringVar(&token, "token", "", "bearer token")
	fs.BoolVar(&asJSON, "json", false, "print raw JSON")
	printUsage := func(w io.Writer) {
		fmt.Fprint(w, "Usage: skillgen jobs [job-id] [flags]\n\nFlags:\n")
		fs.SetOutput(w)
		fs.PrintDefaults()
	}
	fs.Usage = func() { printUsage(stderr) }
	pos, err := parseFlags(fs, printUsage, stdout, args)
	if err != nil {
		return err
	}
	if len(pos) > 1 {
		return &usageError{err: fmt.Errorf("want at most one job id")}
	}
	if filterTag != "" {
		normalized, err := tag.Normalize(filterTag)
		if err != nil {
			return &usageError{err: err}
		}
		filterTag = normalized
	}

	bearer, _, err := config.LoadToken(token)
	if err != nil {
		return err
	}
	client := api.New(config.RegistryBase(registry), bearer)

	if len(pos) == 1 {
		job, err := client.GetJob(ctx, pos[0])
		if err != nil {
			return err
		}
		return printJob(stdout, client.Base, job, asJSON)
	}
	page, err := client.ListJobs(ctx, filterTag, filterStatus, cursor)
	if err != nil {
		return err
	}
	return printJobPage(stdout, page, asJSON)
}

func printJob(stdout io.Writer, base string, job *api.Job, asJSON bool) error {
	if asJSON {
		return writeJSON(stdout, job)
	}
	fmt.Fprintf(stdout, "job:    %s\n", job.JobID)
	fmt.Fprintf(stdout, "status: %s\n", job.Status)
	if job.Tag != nil && *job.Tag != "" {
		fmt.Fprintf(stdout, "tag:    %s\n", *job.Tag)
	}
	if job.Version != nil {
		fmt.Fprintf(stdout, "version: v%d\n", *job.Version)
	}
	if job.Error != nil && *job.Error != "" {
		fmt.Fprintf(stdout, "error:  %s\n", *job.Error)
	}
	if job.Status == "done" && job.Tag != nil {
		fmt.Fprintf(stdout, "skill:  %s/s/%s/latest/SKILL.md\n", base, *job.Tag)
	}
	return nil
}

func printJobPage(stdout io.Writer, page *api.JobPage, asJSON bool) error {
	if asJSON {
		return writeJSON(stdout, page)
	}
	if len(page.Items) == 0 {
		fmt.Fprintln(stdout, "no jobs")
		return nil
	}
	fmt.Fprintln(stdout, "JOB_ID\tSTATUS\tTAG\tDETAIL")
	for _, job := range page.Items {
		tagName := "-"
		if job.Tag != nil && *job.Tag != "" {
			tagName = *job.Tag
		}
		detail := ""
		switch {
		case job.Version != nil:
			detail = fmt.Sprintf("v%d", *job.Version)
		case job.Error != nil && *job.Error != "":
			detail = *job.Error
		}
		fmt.Fprintf(stdout, "%s\t%s\t%s\t%s\n", job.JobID, job.Status, tagName, detail)
	}
	if page.NextCursor != nil && *page.NextCursor != "" {
		fmt.Fprintf(stdout, "\nnext_cursor: %s\n", *page.NextCursor)
	}
	return nil
}
