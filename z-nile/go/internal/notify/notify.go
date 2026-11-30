// Package notify reads notify.toml, formats Slack/Discord/ntfy.sh webhook cards, and records 2xx deliveries in notified.tsv.
package notify

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"znile/internal/web"
)

const (
	maxConfigBytes = 64 << 10
	maxStateBytes  = 8 << 20
	postTimeout    = 2 * time.Second
)

var slackEscaper = strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;")

// Config holds the parsed notification configuration.
type Config struct {
	WebhookURL string
}

func validateWebhookURL(raw string) (*url.URL, error) {
	u, err := url.Parse(raw)
	if err != nil {
		return nil, errors.New("webhook_url is not a valid URL")
	}
	if u.Scheme != "https" || u.Host == "" || u.Hostname() == "" {
		return nil, errors.New("webhook_url must use https:// with a non-empty host")
	}
	return u, nil
}

func parseQuotedValue(val string, lineNo int) (string, error) {
	if strings.HasPrefix(val, `"""`) || strings.HasPrefix(val, `'''`) {
		return "", fmt.Errorf("notify.toml line %d: multiline strings are not supported", lineNo)
	}
	if strings.HasPrefix(val, `"`) {
		var out strings.Builder
		closed := false
		i := 1
		for i < len(val) {
			c := val[i]
			if c == '"' {
				closed = true
				i++
				break
			}
			if c == '\\' {
				i++
				if i >= len(val) {
					return "", fmt.Errorf("notify.toml line %d: unterminated escape", lineNo)
				}
				switch val[i] {
				case '"':
					out.WriteByte('"')
				case '\\':
					out.WriteByte('\\')
				case 'n':
					out.WriteByte('\n')
				case 'r':
					out.WriteByte('\r')
				case 't':
					out.WriteByte('\t')
				default:
					return "", fmt.Errorf("notify.toml line %d: unsupported escape \\%c", lineNo, val[i])
				}
				i++
				continue
			}
			out.WriteByte(c)
			i++
		}
		if !closed {
			return "", fmt.Errorf("notify.toml line %d: unclosed string", lineNo)
		}
		rest := strings.TrimSpace(val[i:])
		if rest != "" && !strings.HasPrefix(rest, "#") {
			return "", fmt.Errorf("notify.toml line %d: unexpected trailing text", lineNo)
		}
		return out.String(), nil
	}
	if strings.HasPrefix(val, "'") {
		end := strings.IndexByte(val[1:], '\'')
		if end < 0 {
			return "", fmt.Errorf("notify.toml line %d: unclosed literal string", lineNo)
		}
		rest := strings.TrimSpace(val[1+end+1:])
		if rest != "" && !strings.HasPrefix(rest, "#") {
			return "", fmt.Errorf("notify.toml line %d: unexpected trailing text", lineNo)
		}
		return val[1 : 1+end], nil
	}
	return "", fmt.Errorf("notify.toml line %d: webhook_url must be a quoted string", lineNo)
}

// ParseConfig parses a strict TOML subset containing webhook_url with an https:// URL.
func ParseConfig(text string) (Config, error) {
	seenURL := false
	var rawURL string
	for idx, rawLine := range strings.Split(text, "\n") {
		lineNo := idx + 1
		line := strings.TrimSpace(strings.TrimRight(rawLine, "\r"))
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if strings.HasPrefix(line, "[") {
			return Config{}, fmt.Errorf("notify.toml line %d: table headers are not supported", lineNo)
		}
		eq := strings.IndexByte(line, '=')
		if eq < 0 {
			return Config{}, fmt.Errorf("notify.toml line %d: expected key = value", lineNo)
		}
		key := strings.TrimSpace(line[:eq])
		val := strings.TrimSpace(line[eq+1:])
		if key != "webhook_url" {
			return Config{}, fmt.Errorf("notify.toml line %d: unknown key %q", lineNo, key)
		}
		if seenURL {
			return Config{}, fmt.Errorf("notify.toml line %d: duplicate webhook_url", lineNo)
		}
		parsed, err := parseQuotedValue(val, lineNo)
		if err != nil {
			return Config{}, err
		}
		seenURL = true
		rawURL = parsed
	}
	if !seenURL {
		return Config{}, errors.New("notify.toml: missing webhook_url")
	}
	if _, err := validateWebhookURL(rawURL); err != nil {
		return Config{}, fmt.Errorf("notify.toml: %w", err)
	}
	return Config{WebhookURL: rawURL}, nil
}

func clipRunes(s string, max int) string {
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	return string(r[:max])
}

// FormatCard formats a waiting item as a Slack, Discord, or ntfy.sh webhook payload.
func FormatCard(webhookURL string, item web.WaitingItem) (contentType string, body []byte, format string, err error) {
	u, err := validateWebhookURL(webhookURL)
	if err != nil {
		return "", nil, "", err
	}
	host := strings.ToLower(u.Hostname())
	switch host {
	case "hooks.slack.com":
		type slackText struct {
			Type string `json:"type"`
			Text string `json:"text"`
		}
		type slackBlock struct {
			Type string    `json:"type"`
			Text slackText `json:"text"`
		}
		payload := struct {
			Text   string       `json:"text"`
			Blocks []slackBlock `json:"blocks"`
		}{
			Text: item.ID + " — " + item.Title + ": " + item.What,
			Blocks: []slackBlock{{
				Type: "section",
				Text: slackText{
					Type: "mrkdwn",
					Text: "*" + slackEscaper.Replace(item.ID) + "* " + slackEscaper.Replace(item.Title) + "\n" + slackEscaper.Replace(item.What),
				},
			}},
		}
		b, err := json.Marshal(payload)
		if err != nil {
			return "", nil, "", err
		}
		return "application/json", b, "slack", nil
	case "discord.com", "discordapp.com":
		type discordEmbed struct {
			Title       string `json:"title"`
			Description string `json:"description"`
		}
		payload := struct {
			Content string         `json:"content"`
			Embeds  []discordEmbed `json:"embeds"`
		}{
			Content: clipRunes("**"+item.ID+"** "+item.Title+" — "+item.What, 2000),
			Embeds: []discordEmbed{{
				Title:       clipRunes(item.ID+" "+item.Title, 256),
				Description: clipRunes(item.What, 4096),
			}},
		}
		b, err := json.Marshal(payload)
		if err != nil {
			return "", nil, "", err
		}
		return "application/json", b, "discord", nil
	default:
		msg := item.ID + " " + item.Title + "\n" + item.What + "\n"
		return "text/plain; charset=utf-8", []byte(msg), "ntfy", nil
	}
}

func rejectNonHTTPS(req *http.Request, via []*http.Request) error {
	if req.URL == nil || req.URL.Scheme != "https" {
		return errors.New("redirect to non-https URL refused")
	}
	if len(via) >= 10 {
		return errors.New("too many redirects")
	}
	return nil
}

// Notifier sends webhook cards for newly waiting items and persists delivered keys in notified.tsv.
type Notifier struct {
	dir      string
	stderr   io.Writer
	client   *http.Client
	lastSkip string
}

// New creates a Notifier reading notify.toml and notified.tsv in dir.
func New(dir string, stderr io.Writer, client *http.Client) *Notifier {
	if stderr == nil {
		stderr = io.Discard
	}
	c := &http.Client{Timeout: postTimeout, CheckRedirect: rejectNonHTTPS}
	if client != nil {
		cloned := *client
		if cloned.CheckRedirect == nil {
			cloned.CheckRedirect = rejectNonHTTPS
		}
		c = &cloned
	}
	return &Notifier{dir: dir, stderr: stderr, client: c}
}

func readRegularCapped(path string, capBytes int64) ([]byte, bool, error) {
	st, err := os.Lstat(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, false, nil
		}
		return nil, true, err
	}
	if !st.Mode().IsRegular() {
		return nil, true, errors.New("not a regular file")
	}
	if st.Size() > capBytes {
		return nil, true, fmt.Errorf("file exceeds %d bytes", capBytes)
	}
	f, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, true, err
	}
	defer f.Close()
	fst, err := f.Stat()
	if err != nil || !fst.Mode().IsRegular() || fst.Size() > capBytes {
		return nil, true, errors.New("not a regular file within size cap")
	}
	b, err := io.ReadAll(io.LimitReader(f, capBytes+1))
	if err != nil {
		return nil, true, err
	}
	if int64(len(b)) > capBytes {
		return nil, true, fmt.Errorf("file exceeds %d bytes", capBytes)
	}
	return b, true, nil
}

func (n *Notifier) readConfig() (Config, string) {
	path := filepath.Join(n.dir, "notify.toml")
	b, exists, err := readRegularCapped(path, maxConfigBytes)
	if !exists {
		return Config{}, "notify.toml is absent; webhook alerts disabled"
	}
	if err != nil {
		return Config{}, "notify.toml cannot be read (symlink, non-regular file, or too large)"
	}
	cfg, err := ParseConfig(string(b))
	if err != nil {
		return Config{}, err.Error()
	}
	return cfg, ""
}

type notifiedRow struct {
	key string
	ts  string
}

func (n *Notifier) readNotified() ([]notifiedRow, map[string]bool, error) {
	path := filepath.Join(n.dir, "notified.tsv")
	b, exists, err := readRegularCapped(path, maxStateBytes)
	if err != nil {
		return nil, nil, err
	}
	seen := map[string]bool{}
	var rows []notifiedRow
	if !exists {
		return rows, seen, nil
	}
	for _, rawLine := range strings.Split(string(b), "\n") {
		line := strings.TrimSpace(strings.TrimRight(rawLine, "\r"))
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		key, ts, ok := strings.Cut(line, "\t")
		if !ok || key == "" {
			continue
		}
		if !seen[key] {
			seen[key] = true
			rows = append(rows, notifiedRow{key: key, ts: ts})
		}
	}
	return rows, seen, nil
}

func (n *Notifier) writeNotified(rows []notifiedRow) error {
	tmp, err := os.CreateTemp(n.dir, ".notified-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	var buf bytes.Buffer
	for _, r := range rows {
		buf.WriteString(r.key)
		buf.WriteByte('\t')
		buf.WriteString(r.ts)
		buf.WriteByte('\n')
	}
	_, werr := tmp.Write(buf.Bytes())
	cerr := tmp.Close()
	if err := errors.Join(werr, cerr, os.Chmod(tmpName, 0o600)); err != nil {
		os.Remove(tmpName)
		return err
	}
	if err := os.Rename(tmpName, filepath.Join(n.dir, "notified.tsv")); err != nil {
		os.Remove(tmpName)
		return err
	}
	return nil
}

func safePostErr(err error) string {
	var ue *url.Error
	if errors.As(err, &ue) && ue.Err != nil {
		return ue.Err.Error()
	}
	return "request failed"
}

// Sync reads notify.toml and notified.tsv, posts any unnotified waiting items, and updates notified.tsv on 2xx.
func (n *Notifier) Sync(ctx context.Context) {
	cfg, skip := n.readConfig()
	if skip != "" {
		if skip != n.lastSkip {
			n.lastSkip = skip
			fmt.Fprintf(n.stderr, "znlive notify: %s\n", skip)
		}
		return
	}
	n.lastSkip = ""

	rows, seen, err := n.readNotified()
	if err != nil {
		fmt.Fprintf(n.stderr, "znlive notify: notified.tsv cannot be read (%v)\n", err)
		return
	}
	items := web.CollectWaiting(filepath.Join(n.dir, "approvals.json"), filepath.Join(n.dir, "themes.json"))
	if len(items) == 0 {
		return
	}
	u, err := validateWebhookURL(cfg.WebhookURL)
	if err != nil {
		return
	}
	host := u.Hostname()

	for _, item := range items {
		if ctx.Err() != nil {
			return
		}
		if seen[item.Key] {
			continue
		}
		ct, body, _, err := FormatCard(cfg.WebhookURL, item)
		if err != nil {
			fmt.Fprintf(n.stderr, "znlive notify: format card for %s failed (%v)\n", item.ID, err)
			continue
		}
		reqCtx, cancel := context.WithTimeout(ctx, postTimeout)
		req, err := http.NewRequestWithContext(reqCtx, http.MethodPost, cfg.WebhookURL, bytes.NewReader(body))
		if err != nil {
			cancel()
			fmt.Fprintf(n.stderr, "znlive notify: build post to %s for %s failed\n", host, item.ID)
			continue
		}
		req.Header.Set("Content-Type", ct)
		resp, err := n.client.Do(req)
		cancel()
		if err != nil {
			fmt.Fprintf(n.stderr, "znlive notify: post to %s for %s failed (%s)\n", host, item.ID, safePostErr(err))
			continue
		}
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		resp.Body.Close()
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			fmt.Fprintf(n.stderr, "znlive notify: post to %s for %s returned %d\n", host, item.ID, resp.StatusCode)
			continue
		}
		seen[item.Key] = true
		rows = append(rows, notifiedRow{key: item.Key, ts: time.Now().UTC().Format(time.RFC3339)})
		if err := n.writeNotified(rows); err != nil {
			fmt.Fprintf(n.stderr, "znlive notify: write notified.tsv failed (%v)\n", err)
		}
	}
}
