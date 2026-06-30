package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"text/tabwriter"
	"time"
)

func main() {
	os.Exit(run())
}

func run() int {
	addr := flag.String("addr", "http://localhost:8080", "submitqueue server address")
	flag.Parse()

	args := flag.Args()
	if len(args) == 0 {
		printUsage()
		return 1
	}

	switch args[0] {
	case "queue":
		return handleQueue(*addr, args[1:])
	case "stats":
		return handleStats(*addr)
	default:
		fmt.Fprintf(os.Stderr, "unknown command: %s\n", args[0])
		printUsage()
		return 1
	}
}

func handleQueue(addr string, args []string) int {
	if len(args) == 0 {
		fmt.Fprintln(os.Stderr, "usage: sqctl queue <list|remove>")
		return 1
	}

	switch args[0] {
	case "list":
		return listQueue(addr)
	case "remove":
		if len(args) < 2 {
			fmt.Fprintln(os.Stderr, "usage: sqctl queue remove <id>")
			return 1
		}
		return removeFromQueue(addr, args[1])
	default:
		fmt.Fprintf(os.Stderr, "unknown queue subcommand: %s\n", args[0])
		return 1
	}
}

func listQueue(addr string) int {
	resp, err := http.Get(addr + "/api/v1/queue")
	if err != nil {
		fmt.Fprintf(os.Stderr, "request failed: %v\n", err)
		return 1
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		fmt.Fprintf(os.Stderr, "server error (%d): %s\n", resp.StatusCode, body)
		return 1
	}

	var changes []struct {
		ID          string    `json:"ID"`
		PRNumber    int       `json:"PRNumber"`
		RepoOwner   string    `json:"RepoOwner"`
		RepoName    string    `json:"RepoName"`
		Author      string    `json:"Author"`
		Status      string    `json:"Status"`
		Priority    int       `json:"Priority"`
		SubmittedAt time.Time `json:"SubmittedAt"`
	}

	if err := json.NewDecoder(resp.Body).Decode(&changes); err != nil {
		fmt.Fprintf(os.Stderr, "decoding response: %v\n", err)
		return 1
	}

	w := tabwriter.NewWriter(os.Stdout, 0, 4, 2, ' ', 0)
	fmt.Fprintln(w, "ID\tPR\tREPO\tAUTHOR\tSTATUS\tPRIORITY\tSUBMITTED")
	for _, c := range changes {
		fmt.Fprintf(w, "%s\t#%d\t%s/%s\t%s\t%s\t%d\t%s\n",
			c.ID[:8], c.PRNumber, c.RepoOwner, c.RepoName,
			c.Author, c.Status, c.Priority,
			c.SubmittedAt.Format(time.RFC3339))
	}
	w.Flush()
	return 0
}

func removeFromQueue(addr string, id string) int {
	req, err := http.NewRequest(http.MethodDelete, addr+"/api/v1/queue/"+id, nil)
	if err != nil {
		fmt.Fprintf(os.Stderr, "creating request: %v\n", err)
		return 1
	}

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		fmt.Fprintf(os.Stderr, "request failed: %v\n", err)
		return 1
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusNoContent {
		body, _ := io.ReadAll(resp.Body)
		fmt.Fprintf(os.Stderr, "server error (%d): %s\n", resp.StatusCode, body)
		return 1
	}

	fmt.Printf("removed %s from queue\n", id)
	return 0
}

func handleStats(addr string) int {
	resp, err := http.Get(addr + "/api/v1/stats")
	if err != nil {
		fmt.Fprintf(os.Stderr, "request failed: %v\n", err)
		return 1
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		fmt.Fprintf(os.Stderr, "server error (%d): %s\n", resp.StatusCode, body)
		return 1
	}

	var stats map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&stats); err != nil {
		fmt.Fprintf(os.Stderr, "decoding response: %v\n", err)
		return 1
	}

	w := tabwriter.NewWriter(os.Stdout, 0, 4, 2, ' ', 0)
	for key, val := range stats {
		fmt.Fprintf(w, "%s\t%v\n", key, val)
	}
	w.Flush()
	return 0
}

func printUsage() {
	fmt.Fprintln(os.Stderr, "usage: sqctl <command>")
	fmt.Fprintln(os.Stderr, "")
	fmt.Fprintln(os.Stderr, "commands:")
	fmt.Fprintln(os.Stderr, "  queue list         list pending changes")
	fmt.Fprintln(os.Stderr, "  queue remove <id>  remove a change from the queue")
	fmt.Fprintln(os.Stderr, "  stats              show queue statistics")
}
