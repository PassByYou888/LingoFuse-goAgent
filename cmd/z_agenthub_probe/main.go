// Command z_agenthub_probe is the interoperability probe for LingoFuse-goAgent.
package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"strings"
	"time"

	agenthub "github.com/PassByYou888/LingoFuse-goAgent"
)

type probeOptions struct {
	endpoint    string
	appName     string
	token       string
	timeoutMs   int
	sessionID   string
	title       string
	keepSession bool
	deleteFlag  bool
	chat        string
	help        bool
}

func envOr(name, fallback string) string {
	if value := strings.TrimSpace(os.Getenv(name)); value != "" {
		return value
	}
	return fallback
}

func parseArgs(args []string) (probeOptions, error) {
	fs := flag.NewFlagSet("z_agenthub_probe", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)

	var opts probeOptions
	fs.StringVar(&opts.endpoint, "endpoint", envOr("Z_AGENTHUB_ENDPOINT", agenthub.DefaultEndpoint), "LingoFuse endpoint")
	fs.StringVar(&opts.appName, "app", envOr("Z_AGENTHUB_APP", agenthub.DefaultAppName), "target application name")
	fs.StringVar(&opts.token, "token", envOr("Z_AGENTHUB_TOKEN", ""), "optional auth token")
	fs.IntVar(&opts.timeoutMs, "timeout", 10000, "timeout in milliseconds")
	fs.StringVar(&opts.sessionID, "session", envOr("Z_AGENTHUB_SESSION", ""), "existing session id")
	fs.StringVar(&opts.title, "title", "go-agent probe", "new session title")
	fs.BoolVar(&opts.keepSession, "keep-session", false, "keep the created session")
	fs.BoolVar(&opts.deleteFlag, "delete-session", false, "delete the session before exit")
	fs.StringVar(&opts.chat, "chat", "", "optional chat message")
	fs.BoolVar(&opts.help, "help", false, "print usage")
	fs.BoolVar(&opts.help, "h", false, "print usage")

	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			opts.help = true
			return opts, nil
		}
		return opts, err
	}
	if len(fs.Args()) > 0 {
		return opts, fmt.Errorf("unexpected arguments: %s", strings.Join(fs.Args(), " "))
	}
	return opts, nil
}

func usage() {
	fmt.Fprintln(os.Stderr, "Usage: z_agenthub_probe [--endpoint ADDR] [--app APP] [--token TOKEN]")
	fmt.Fprintln(os.Stderr, "  [--timeout MS] [--session ID] [--title TEXT] [--keep-session] [--chat MESSAGE]")
	fmt.Fprintln(os.Stderr, "  [--delete-session]")
}

func sliceLen(value any) int {
	if list, ok := value.([]any); ok {
		return len(list)
	}
	return 0
}

func boolValue(value any) bool {
	b, ok := value.(bool)
	return ok && b
}

func run(opts probeOptions) (map[string]any, error) {
	if opts.timeoutMs <= 0 {
		opts.timeoutMs = 10000
	}
	client := agenthub.New(agenthub.Options{
		Endpoint: opts.endpoint,
		AppName:  opts.appName,
		Timeout:  time.Duration(opts.timeoutMs) * time.Millisecond,
		Token:    opts.token,
	})
	defer client.Close()

	if err := client.Connect(); err != nil {
		return nil, err
	}

	info, err := client.ServiceInfo()
	if err != nil {
		return nil, err
	}
	health, err := client.Health()
	if err != nil {
		return nil, err
	}
	manifest, err := client.Manifest()
	if err != nil {
		return nil, err
	}
	tools, err := client.Tools()
	if err != nil {
		return nil, err
	}

	createdHere := false
	sessionID := strings.TrimSpace(opts.sessionID)
	if sessionID == "" {
		created, err := client.CreateSession(opts.title, "default")
		if err != nil {
			return nil, err
		}
		sessionID = created.ID
		createdHere = true
	}

	session, err := client.GetSession(sessionID)
	if err != nil {
		return nil, err
	}
	listed, err := client.ListSessions(100)
	if err != nil {
		return nil, err
	}
	listContains := false
	for _, item := range listed.Sessions {
		if item.ID == sessionID {
			listContains = true
			break
		}
	}

	result := map[string]any{
		"language":              "go",
		"client":                "LingoFuse-goAgent",
		"endpoint":              opts.endpoint,
		"app":                   opts.appName,
		"service":               info["name"],
		"version":               info["version"],
		"app_name":              info["app_name"],
		"apis_count":            sliceLen(info["apis"]),
		"health_ok":             boolValue(health["ok"]),
		"manifest_kind":         manifest["kind"],
		"tools_count":           sliceLen(tools["tools"]),
		"session_id":            session.ID,
		"session_title":         session.Title,
		"session_ok":            session.ID == sessionID,
		"list_count":            listed.Count,
		"list_contains_session": listContains,
		"roundtrip":             true,
	}

	if strings.TrimSpace(opts.chat) != "" {
		chatResult, chatErr := client.Chat(opts.chat, agenthub.ChatOptions{SessionID: sessionID})
		if chatErr != nil {
			result["chat_ok"] = false
			result["chat_error"] = chatErr.Error()
		} else {
			result["chat_ok"] = true
			result["chat_task_id"] = chatResult.TaskID
			result["chat_answer"] = chatResult.Answer
		}
	}

	if (createdHere && !opts.keepSession) || opts.deleteFlag {
		if err := client.DeleteSession(sessionID); err != nil {
			return nil, err
		}
		result["session_deleted"] = true
	}

	return result, nil
}

func main() {
	opts, err := parseArgs(os.Args[1:])
	if err != nil {
		fmt.Fprintf(os.Stderr, "[go-agent probe] %v\n", err)
		usage()
		os.Exit(2)
	}
	if opts.help {
		usage()
		return
	}
	result, err := run(opts)
	if err != nil {
		fmt.Fprintf(os.Stderr, "[go-agent probe] ERROR: %v\n", err)
		os.Exit(1)
	}
	buf, err := json.Marshal(result)
	if err != nil {
		fmt.Fprintf(os.Stderr, "[go-agent probe] ERROR: %v\n", err)
		os.Exit(1)
	}
	fmt.Println(string(buf))
}
