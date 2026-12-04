package main

import (
	"bytes"
	"encoding/json"
	jsonv2 "encoding/json/v2"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/tracerbiubiubiu/zhuzhao/internal/model"
)

const usage = `config-promotion export|plan|apply|review --url CORE_URL [options]
Reads an existing interactive Core access token from stdin.
export/review: --type CODE [--type CODE] [--template CODE]
plan:          --bundle FILE
apply:         --bundle FILE --plan FILE --operation-id ID --confirm [--change-ref ID]
Writes JSON to stdout. Uses HTTPS, or HTTP on loopback for local Core.
`

type codes []string

func (c *codes) String() string { return strings.Join(*c, ",") }
func (c *codes) Set(code string) error {
	*c = append(*c, code)
	return nil
}

func main() {
	if err := run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr); err != nil {
		fmt.Fprintln(os.Stderr, "config-promotion:", err)
		os.Exit(1)
	}
}

func run(args []string, stdin io.Reader, stdout, stderr io.Writer) error {
	if len(args) == 0 {
		return errors.New("choose export, plan, apply or review (see --help)")
	}
	if args[0] == "--help" || args[0] == "-h" || args[0] == "help" {
		_, err := io.WriteString(stdout, usage)
		return err
	}
	action := args[0]
	flags := flag.NewFlagSet(action, flag.ContinueOnError)
	flags.SetOutput(stderr)
	flags.Usage = func() { _, _ = io.WriteString(stderr, usage) }
	base := flags.String("url", "", "Core origin")
	var types, templates codes
	var bundleFile, planFile, operation, changeRef string
	var confirm bool
	switch action {
	case "export", "review":
		flags.Var(&types, "type", "stable type code, repeatable")
		flags.Var(&templates, "template", "stable template code, repeatable")
	case "apply":
		flags.StringVar(&planFile, "plan", "", "reviewed plan file")
		flags.StringVar(&operation, "operation-id", "", "original operation identifier")
		flags.StringVar(&changeRef, "change-ref", "", "nonsecret change reference")
		flags.BoolVar(&confirm, "confirm", false, "confirm the exact reviewed plan")
		flags.StringVar(&bundleFile, "bundle", "", "exported bundle file")
	case "plan":
		flags.StringVar(&bundleFile, "bundle", "", "exported bundle file")
	default:
		return errors.New("unknown command (see --help)")
	}
	if err := flags.Parse(args[1:]); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	if flags.NArg() != 0 {
		return errors.New("unexpected arguments")
	}
	endpoint, err := promotionEndpoint(*base, action)
	if err != nil {
		return err
	}

	method := http.MethodGet
	var body []byte
	if action == "export" || action == "review" {
		if len(types) == 0 {
			return errors.New("select at least one --type")
		}
		endpoint.RawQuery = (url.Values{"type": types, "template": templates}).Encode()
	} else {
		method = http.MethodPost
		body, err = readDocument(bundleFile, model.TicketPromotionMaxBundle)
		if err != nil {
			return err
		}
		if action == "apply" {
			if !confirm || operation == "" || planFile == "" {
				return errors.New("apply requires --plan, --operation-id and --confirm")
			}
			body, err = confirmation(body, planFile, changeRef)
			if err != nil {
				return err
			}
		}
	}
	credential, err := io.ReadAll(io.LimitReader(stdin, 8193))
	token := strings.TrimSpace(string(credential))
	if err != nil || len(token) == 0 || len(credential) > 8192 || strings.ContainsAny(token, " \t\r\n") {
		return errors.New("provide one Core access token on stdin")
	}
	req, err := http.NewRequest(method, endpoint.String(), bytes.NewReader(body))
	if err != nil {
		return errors.New("invalid Core request")
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if operation != "" {
		req.Header.Set("Idempotency-Key", operation)
	}
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.Proxy = nil
	defer transport.CloseIdleConnections()
	client := &http.Client{Transport: transport, Timeout: 45 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, err := client.Do(req)
	if err != nil {
		return errors.New("Core request failed; after an ambiguous apply retry the original request and operation ID")
	}
	defer res.Body.Close()
	var envelope struct {
		Code *int            `json:"code"`
		Data json.RawMessage `json:"data"`
	}
	raw, err := io.ReadAll(io.LimitReader(res.Body, (8<<20)+1))
	if err != nil || len(raw) > 8<<20 || json.Unmarshal(raw, &envelope) != nil || envelope.Code == nil {
		return fmt.Errorf("unexpected Core response (HTTP %d)", res.StatusCode)
	}
	if res.StatusCode != http.StatusOK || *envelope.Code != 0 {
		return fmt.Errorf("Core rejected %s (HTTP %d, code %d)", action, res.StatusCode, *envelope.Code)
	}
	if len(envelope.Data) == 0 {
		return errors.New("Core returned no data")
	}
	return json.NewEncoder(stdout).Encode(envelope.Data)
}

func promotionEndpoint(base, action string) (*url.URL, error) {
	u, err := url.Parse(base)
	if err != nil || u.User != nil || u.RawQuery != "" || u.Fragment != "" || (u.Path != "" && u.Path != "/") || u.Host == "" {
		return nil, errors.New("--url must be a Core origin without credentials, path or query")
	}
	ip := net.ParseIP(u.Hostname())
	if u.Scheme != "https" && (u.Scheme != "http" || ip == nil || !ip.IsLoopback()) {
		return nil, errors.New("--url requires HTTPS or a literal HTTP loopback address")
	}
	u.Path = model.TicketPromotionPath + "/" + action
	return u, nil
}

func readDocument(path string, limit int64) ([]byte, error) {
	if path == "" {
		return nil, errors.New("specify the configuration document")
	}
	file, err := os.Open(path)
	if err != nil {
		return nil, errors.New("cannot open the configuration document")
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() {
		return nil, errors.New("configuration document must be a regular file")
	}
	raw, err := io.ReadAll(io.LimitReader(file, limit+1))
	if err != nil || int64(len(raw)) > limit || !json.Valid(raw) {
		return nil, errors.New("invalid or oversized configuration document")
	}
	return raw, nil
}

func confirmation(bundle []byte, planFile, changeRef string) ([]byte, error) {
	raw, err := readDocument(planFile, 8<<20)
	if err != nil {
		return nil, err
	}
	var plan model.PromotionPlan
	if err = jsonv2.Unmarshal(raw, &plan, jsonv2.RejectUnknownMembers(true)); err != nil || plan.Target == "" || plan.PlanSHA256 == "" || plan.BundleSHA256 == "" {
		return nil, errors.New("plan file lacks the reviewed target or digests")
	}
	digest, err := plan.ConfirmationDigest()
	if err != nil || digest != plan.PlanSHA256 {
		return nil, errors.New("plan contents differ from the reviewed digest; export a new plan from Core")
	}
	return json.Marshal(struct {
		Bundle       json.RawMessage `json:"bundle"`
		Target       string          `json:"target"`
		BundleSHA256 string          `json:"bundle_sha256"`
		PlanSHA256   string          `json:"plan_sha256"`
		ChangeRef    string          `json:"change_ref,omitempty"`
	}{bundle, plan.Target, plan.BundleSHA256, plan.PlanSHA256, changeRef})
}
